//go:build !linux || gtk3

package main

// releaseCompatible is whether a release binary runs wherever this build does.
// Linux releases need GTK 3, which a GTK 4 build's system may not have.
const releaseCompatible = true
