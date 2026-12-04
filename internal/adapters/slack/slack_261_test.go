/*
Copyright 2026 The thopus Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package slack

import (
	"strings"
	"testing"
	"time"
)

// TestUnreadableFrameLogIsRateLimited covers #261: a burst of frames that do
// not parse logs one line, the first; after unreadableLogEvery the next
// frame logs one more, with the running count and how many were dropped
// since the line before. Every frame is still counted.
func TestUnreadableFrameLogIsRateLimited(t *testing.T) {
	f := newFeed()
	defer f.close()
	logs := &logCapture{}
	f.log = logs.logger()
	clock := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	f.now = func() time.Time { return clock }

	for range 50 {
		f.dropUnreadable()
	}
	if got := logs.lines; len(got) != 1 || !strings.Contains(got[0], `"unreadable"=1`) {
		t.Fatalf("a burst of 50 unreadable frames logged %q, want one line with the count 1", got)
	}
	clock = clock.Add(unreadableLogEvery - time.Second)
	f.dropUnreadable()
	if len(logs.lines) != 1 {
		t.Fatalf("a frame within the interval logged %q, want no new line", logs.lines[1:])
	}
	clock = clock.Add(time.Second)
	f.dropUnreadable()
	f.dropUnreadable()
	if got := logs.lines; len(got) != 2 ||
		!strings.Contains(got[1], `"unreadable"=52`) || !strings.Contains(got[1], `"sinceLastLine"=51`) {
		t.Fatalf("after the interval the log = %q, want a second line with the count 52, 51 since the first", got)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.unreadable != 53 {
		t.Errorf("counted %d unreadable frames, want 53", f.unreadable)
	}
}
