package aptcmd

import "testing"

func TestHasDownloadFailure(t *testing.T) {
	failed := "Get:1 http://mirror.example/ubuntu noble InRelease\n" +
		"Err:2 http://mirror.example/ubuntu noble-updates InRelease\n" +
		"W: Failed to fetch http://mirror.example/ubuntu/dists/noble-updates/InRelease\n"
	if !HasDownloadFailure(failed) {
		t.Fatal("failed APT update output was accepted")
	}
	if HasDownloadFailure("Hit:1 http://mirror.example/ubuntu noble InRelease\nReading package lists...\n") {
		t.Fatal("successful APT update output was rejected")
	}
}
