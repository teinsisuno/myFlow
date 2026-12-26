//go:build bindings

package main

// Mode bindings (wails build/generate) tidak boleh menunjukkan dialog
// single-instance atau memegang mutex aplikasi: proses generator binding
// berjalan singkat dan aman berdampingan dengan aplikasi yang sedang terbuka.
const singleInstanceMutexName = `Local\MyFlow.SingleInstance`

func acquireSingleInstance(string) (release func(), alreadyRunning bool) {
	return func() {}, false
}

func showAlreadyRunningMessage() {}
