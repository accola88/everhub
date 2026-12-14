package dualsense

// License: GPL-3.0 or later

import (
	"errors"

	"golang.org/x/sys/unix"
)

const uhidPath = "/dev/uhid"

// pollTime is how long a Read waits for an event; Close waits at most this long for the reader
const pollTime = 200 // ms

type uhidFile struct{ fd int }

func openUhidFile() (file, error) {
	fd, err := unix.Open(uhidPath, unix.O_RDWR|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	return &uhidFile{fd: fd}, nil
}

func (u *uhidFile) Read(p []byte) (int, error) {
	fds := []unix.PollFd{{Fd: int32(u.fd), Events: unix.POLLIN}}
	n, err := unix.Poll(fds, pollTime)
	if err != nil {
		if errors.Is(err, unix.EINTR) {
			return 0, nil
		}
		return 0, err
	}
	if n == 0 {
		return 0, nil
	}
	if fds[0].Revents&(unix.POLLHUP|unix.POLLERR|unix.POLLNVAL) != 0 && fds[0].Revents&unix.POLLIN == 0 {
		return 0, errors.New("uhid closed")
	}
	r, err := unix.Read(u.fd, p)
	if errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EINTR) {
		return 0, nil
	}
	return r, err
}

func (u *uhidFile) Write(p []byte) (int, error) {
	for {
		n, err := unix.Write(u.fd, p)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		return n, err
	}
}

func (u *uhidFile) Close() error { return unix.Close(u.fd) }
