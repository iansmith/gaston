package main

// patchPackage builds GNU patch and runs "make check".
func patchPackage() pkg { return gnu("patch", "patch-2.7.6") }
