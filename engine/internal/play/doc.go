// Package play is smart play's brain in the engine: which source to play and
// in what quality, whether a source is fast enough, and when a start waits
// for a buffer. The rules were the UI's (ui/src/smartPlay); the decision
// vectors in testdata, exported from the UI's tests, pin the port to them.
package play
