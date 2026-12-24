//go:build !windows

package main

// singleInstanceMutexName hanya bermakna di Windows.
const singleInstanceMutexName = `Local\MyFlow.SingleInstance`

func acquireSingleInstance(string) (release func(), alreadyRunning bool) {
	return func() {}, false
}

func showAlreadyRunningMessage() {}
