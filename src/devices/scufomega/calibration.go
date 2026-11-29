package scufomega

// Guided calibration of triggers and sticks. Nothing is stored before ApplyCalibration; until then an
// abort keeps the old calibration. Only the inputs listed in the apply are stored.
//
// ApplyCalibration is the only command that changes the stored calibration of the controller, so it refuses unless the
// driver itself saw both measuring steps of every requested input end with status "done" in this session (calState).

import (
	"OpenLinkHub/src/logger"
	"errors"
	"fmt"
	"sort"
	"time"
)

const (
	cmdCalibrationRun    = uint16(39)
	cmdCalibrationStore  = uint16(41)
	cmdGetCalibrationLog = uint16(55)

	evtCalibrationProgress = uint16(13)
	evtCalibrationStored   = uint16(14)

	calibrationStart = byte(0)
	calibrationAbort = byte(1)
)

// CalibrationSteps are the measuring steps
var CalibrationSteps = map[int]string{
	0: "Left trigger resting", 1: "Right trigger resting", 2: "Left trigger fully pressed", 3: "Right trigger fully pressed",
	4: "Left stick resting", 5: "Left stick circles", 6: "Right stick resting", 7: "Right stick circles",
}

// CalibrationInputs are what can be stored, with the steps each needs
var CalibrationInputs = map[int][]int{0: {0, 2}, 1: {1, 3}, 2: {4, 5}, 3: {6, 7}}

// Reasons ApplyCalibration refuses; the UI shows their text
var (
	// ErrCalibrationNotMeasured: a measuring step of a requested input did not run, did not end with status "done" or
	// was cleared by an abort, an apply or a lost connection
	ErrCalibrationNotMeasured = errors.New("calibration not measured: run both measuring steps of the input first")
	// ErrCalibrationBusy: a measuring step is still running
	ErrCalibrationBusy = errors.New("calibration step still running")
	// ErrCalibrationInput: no inputs, too many, or an input that does not exist
	ErrCalibrationInput = errors.New("invalid calibration input")
	// ErrCalibrationOffline: the controller is not reachable
	ErrCalibrationOffline = errors.New("controller not connected")
)

// maxCalibrationInputs bounds a request before it is looked at (the controller has len(CalibrationInputs) inputs)
const maxCalibrationInputs = 16

// calState is what this session saw of the measuring steps. It is changed only under Device.mutex and only by steps
// the driver started itself: a notification for another step does not count.
type calState struct {
	active   bool         // a step was started and has not reported its end yet
	step     int          // that step
	measured map[int]bool // steps that ended with status "done" since they were last started
}

// started notes that a step was sent; whatever it measured before is void
func (c *calState) started(step int) {
	c.active, c.step = true, step
	delete(c.measured, step)
}

// reported notes the status the controller sent for a step (0 = still measuring, 1 = done, other = failed)
func (c *calState) reported(step, status int) {
	if !c.active || c.step != step || status == 0 {
		return
	}
	c.active = false
	if status == 1 {
		if c.measured == nil {
			c.measured = map[int]bool{}
		}
		c.measured[step] = true
	}
}

// reset forgets everything: after an abort, after an apply, when the connection was lost
func (c *calState) reset() {
	*c = calState{}
}

// check validates the inputs of an apply and returns them without duplicates, ascending
func (c *calState) check(inputs []int) ([]int, error) {
	if len(inputs) == 0 || len(inputs) > maxCalibrationInputs {
		return nil, ErrCalibrationInput
	}
	seen := map[int]bool{}
	var unique []int
	for _, in := range inputs {
		if _, ok := CalibrationInputs[in]; !ok {
			return nil, ErrCalibrationInput
		}
		if !seen[in] {
			seen[in] = true
			unique = append(unique, in)
		}
	}
	sort.Ints(unique)
	if c.active {
		return nil, ErrCalibrationBusy
	}
	for _, in := range unique {
		for _, step := range CalibrationInputs[in] {
			if !c.measured[step] {
				return nil, ErrCalibrationNotMeasured
			}
		}
	}
	return unique, nil
}

// CalibrationStatus is the last state the controller reported.
// A published CalibrationStatus is never changed in place (the HTTP handlers read it without the lock).
type CalibrationStatus struct {
	Step    int // CalibrationSteps, 255 = none
	Status  int // 0 active, 1 done, other = failed
	SubStep int
	Applied []int // inputs of the last apply
	Time    time.Time
}

// handleCalibrationNotification stores calibration notifications
func (d *Device) handleCalibrationNotification(id uint16, data []byte) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	next := CalibrationStatus{Step: 255}
	if d.Calibration != nil {
		next = *d.Calibration
	}
	switch id {
	case evtCalibrationProgress:
		if len(data) < 3 {
			return
		}
		next.Step, next.Status, next.SubStep = int(data[0]), int(data[1]), int(data[2])
		next.Time = time.Now()
		d.cal.reported(next.Step, next.Status)
	case evtCalibrationStored:
		var inputs []int
		if len(data) > 0 {
			for i := 0; i < int(data[0]) && 1+i < len(data); i++ {
				inputs = append(inputs, int(data[1+i]))
			}
		}
		next.Applied, next.Time = inputs, time.Now()
	}
	d.Calibration = &next
}

// CalibrationControl starts or aborts one measuring step; 1 = accepted
func (d *Device) CalibrationControl(abort bool, step int) uint8 {
	if _, ok := CalibrationSteps[step]; !ok || !d.isConnected() {
		return 0
	}
	op := calibrationStart
	d.mutex.Lock()
	previous := d.Calibration
	if abort {
		// an abort voids every measurement, also when the controller does not confirm it
		op = calibrationAbort
		d.cal.reset()
	} else {
		// noted before the command goes out: the step can only end after the controller got it
		d.cal.started(step)
		d.Calibration = &CalibrationStatus{Step: step, Status: -1, Time: time.Now()}
	}
	d.mutex.Unlock()
	if _, err := d.t.write(addrGamepad, cmdCalibrationRun, op, byte(step)); err != nil {
		logger.Log(logger.Fields{"error": err, "serial": d.Serial, "step": step}).Warn("Calibration control refused")
		if !abort {
			d.mutex.Lock()
			d.cal.active = false // the step may still run, but what it reports no longer counts
			d.Calibration = previous
			d.mutex.Unlock()
		}
		return 0
	}
	if abort {
		d.mutex.Lock()
		d.Calibration = &CalibrationStatus{Step: step, Status: -1, Time: time.Now()}
		d.mutex.Unlock()
	}
	return 1
}

// ApplyCalibration stores the measured calibration of the listed inputs in the controller. It refuses (nothing is
// sent) unless both measuring steps of every input ended with status "done" in this session; duplicate inputs count
// once, unknown ones are refused. Whatever the answer of the controller, the measurements are void afterwards.
func (d *Device) ApplyCalibration(inputs []int) error {
	if !d.isConnected() {
		return ErrCalibrationOffline
	}
	d.mutex.Lock()
	unique, err := d.cal.check(inputs)
	if err == nil {
		d.cal.reset() // one apply per measurement, also when the controller fails to confirm it
	}
	d.mutex.Unlock()
	if err != nil {
		logger.Log(logger.Fields{"error": err, "serial": d.Serial, "inputs": fmt.Sprint(inputs)}).Warn("Calibration apply refused")
		return err
	}
	args := []byte{byte(len(unique))}
	for _, in := range unique {
		args = append(args, byte(in))
	}
	if _, err := d.t.write(addrGamepad, cmdCalibrationStore, args...); err != nil {
		logger.Log(logger.Fields{"error": err, "serial": d.Serial, "inputs": fmt.Sprint(unique)}).Warn("Calibration apply refused")
		return err
	}
	return nil
}

// ReadCalibrationHistory reads the raw calibration history (the layout is not parsed yet)
func (d *Device) ReadCalibrationHistory() []byte {
	data, err := d.t.command(addrGamepad, cmdGetCalibrationLog)
	if err != nil {
		return nil
	}
	d.mutex.Lock()
	d.CalibrationHistory = fmt.Sprintf("% x", data)
	d.mutex.Unlock()
	return data
}
