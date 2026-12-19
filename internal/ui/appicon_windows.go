package ui

import (
	"runtime"
	"unsafe"
)

// appIcons 从当前 EXE 嵌入的图标资源提取大、小图标，供窗口类、标题栏与任务栏使用
// 测试二进制没有嵌入图标时返回 0，窗口仍按系统默认方式创建
func appIcons() (large, small uintptr) {
	path := make([]uint16, 1024)
	n := call(kernel, "GetModuleFileNameW", 0, uintptr(unsafe.Pointer(&path[0])), uintptr(len(path)))
	if n == 0 || int(n) >= len(path) {
		return 0, 0
	}
	call(shell, "ExtractIconExW", uintptr(unsafe.Pointer(&path[0])), 0, uintptr(unsafe.Pointer(&large)), uintptr(unsafe.Pointer(&small)), 1)
	runtime.KeepAlive(path)
	return large, small
}
