package server

// Deleting uploaded LCD images from the modern UI (pure addition).
// DELETE /api/ui/lcd/image/delete {name}
// Refused while a device has the image set as its LCD image (in any mode: the drivers would quietly switch to
// another image or mode) or while the "Animation" mode draws on it. The reply then names the devices. Also refused
// when a device cannot say which image it uses.

import (
	"OpenLinkHub/src/common"
	"OpenLinkHub/src/devices"
	"OpenLinkHub/src/devices/lcd"
	"OpenLinkHub/src/logger"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"slices"
	"sort"
)

type uiLcdDeleteRequest struct {
	Name string `json:"name"`
}

type uiLcdDeleteRefusal struct {
	Reason  string   `json:"reason"`            // "inUse", "animation" or "unchecked"
	Devices []string `json:"devices,omitempty"` // products whose LCD uses the image
}

// uiLcdImageUse is the set of images one device is set to show
type uiLcdImageUse struct {
	product string
	images  []string
}

// uiLcdDeviceImages is a variable so tests can replace it
var uiLcdDeviceImages = collectUiLcdDeviceImages

// collectUiLcdDeviceImages asks every device with an LCD for the images it is set to show. The drivers answer through
// devices.CallDeviceMethod, under the lock that the requests changing the selection also hold, so no device struct is
// read while a request changes it (the former way, marshalling the whole device to JSON, did). A device that can pick
// an image but cannot say which one is an error: the image must not be deleted when it cannot be checked.
func collectUiLcdDeviceImages() ([]uiLcdImageUse, error) {
	list := devices.SnapshotDevices()
	serials := make([]string, 0, len(list))
	for serial := range list {
		serials = append(serials, serial)
	}
	sort.Strings(serials)

	var uses []uiLcdImageUse
	for _, serial := range serials {
		instance := reflect.ValueOf(devices.LookupDevice(serial))
		if !instance.IsValid() || !instance.MethodByName("UpdateDeviceLcdImage").IsValid() {
			continue // no LCD image on this device
		}
		product := serial
		if device := list[serial]; device != nil && device.Product != "" {
			product = device.Product
		}
		if !instance.MethodByName("GetLcdImagesInUse").IsValid() {
			return nil, fmt.Errorf("%s cannot report its LCD image", product)
		}
		results := devices.CallDeviceMethod(serial, "GetLcdImagesInUse")
		if len(results) != 1 {
			return nil, fmt.Errorf("%s did not report its LCD image", product)
		}
		images, ok := results[0].Interface().([]string)
		if !ok {
			return nil, fmt.Errorf("%s reported its LCD image in an unknown form", product)
		}
		uses = append(uses, uiLcdImageUse{product: product, images: images})
	}
	return uses, nil
}

// uiLcdImageUsers returns the products whose LCD is set to show the image. It fails when a device cannot be checked.
func uiLcdImageUsers(name string) ([]string, error) {
	uses, err := uiLcdDeviceImages()
	if err != nil {
		return nil, err
	}
	var users []string
	for _, use := range uses {
		if slices.Contains(use.images, name) {
			users = append(users, use.product)
		}
	}
	sort.Strings(users)
	return users, nil
}

func deleteUiLcdImage(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, uiLcdMaxBody))
	req := &uiLcdDeleteRequest{}
	if err == nil {
		err = json.Unmarshal(body, req)
	}
	if err != nil || !common.AlphanumericRegex.MatchString(req.Name) {
		uiLcdFail(w, "invalid request")
		return
	}
	if lcd.GetLcdImage(req.Name) == nil {
		uiLcdFail(w, lcd.ErrUiImageMissing.Error())
		return
	}

	refuse := func(refusal uiLcdDeleteRefusal, detail string) {
		data, _ := json.Marshal(refusal)
		resp := &Response{Code: http.StatusOK, Status: 0, Message: "Unable to delete the image: " + detail, Data: json.RawMessage(data)}
		resp.Send(w)
	}
	users, err := uiLcdImageUsers(req.Name)
	if err != nil {
		logger.Log(logger.Fields{"error": err, "image": req.Name}).Warn("Unable to check which devices use an LCD image")
		refuse(uiLcdDeleteRefusal{Reason: "unchecked"}, "not every device could be checked ("+err.Error()+")")
		return
	}
	if len(users) > 0 {
		refuse(uiLcdDeleteRefusal{Reason: "inUse", Devices: users}, "it is the LCD image of a device")
		return
	}
	if lcd.UiImageIsAnimationBackground(req.Name) {
		refuse(uiLcdDeleteRefusal{Reason: "animation"}, "it is the background of the animation mode")
		return
	}

	if err = lcd.DeleteUiImage(req.Name); err != nil {
		if errors.Is(err, lcd.ErrUiImageAnimation) {
			refuse(uiLcdDeleteRefusal{Reason: "animation"}, err.Error())
			return
		}
		uiLcdFail(w, err.Error())
		return
	}
	resp := &Response{Code: http.StatusOK, Status: 1}
	resp.Send(w)
}
