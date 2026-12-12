//go:build !unix

package library

// DiskFreeBytes — заглушка для ОС без unix-statfs: проверка места
// пропускается (см. CheckDiskSpace).
func DiskFreeBytes(path string) int64 {
	return -1
}

// diskTotalBytes — заглушка для ОС без unix-statfs.
func diskTotalBytes(path string) int64 {
	return -1
}

// SameFilesystem — заглушка: определить общую ФС нельзя, поэтому не мешаем
// авточистке работать как раньше.
func SameFilesystem(a, b string) bool {
	return true
}
