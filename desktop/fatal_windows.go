//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var messageBoxW = user32.NewProc("MessageBoxW")

// showFatal 在 GUI 壳没有控制台时把启动错误显示出来，避免双击后“无响应”。
func showFatal(title, text string) {
	t, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	c, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return
	}
	const mbIconError = 0x00000010
	_, _, _ = messageBoxW.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), mbIconError)
}
