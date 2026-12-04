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

package model

import (
	"strings"
	"testing"
)

func TestParsePrice(t *testing.T) {
	for _, tc := range []struct {
		spec  string
		model string
		price Price
		err   string
	}{
		{spec: "gpt-5.1-codex=1.25,10,0.125,0", model: "gpt-5.1-codex", price: Price{1.25, 10, 0.125, 0}},
		{spec: "qwen3:32b=0,0", model: "qwen3:32b", price: Price{}},
		{spec: "claude-sonnet-5-5=3,15", model: "claude-sonnet-5-5", price: Price{Input: 3, Output: 15}},
		{spec: "gpt=1", err: "want 2 or 4 prices"},
		{spec: "gpt=1,2,3", err: "want 2 or 4 prices"},
		{spec: "gpt=1,-2", err: "is not a price"},
		{spec: "gpt=1,NaN", err: "is not a price"},
		{spec: "gpt=1,two", err: "is not a price"},
		{spec: "=1,2", err: "want <model>="},
		{spec: "gpt 5=1,2", err: "want <model>="},
		{spec: "gpt", err: "want <model>="},
	} {
		model, price, err := ParsePrice(tc.spec)
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("ParsePrice(%q) = %v, want an error saying %q", tc.spec, err, tc.err)
			}
			continue
		}
		if err != nil || model != tc.model || price != tc.price {
			t.Errorf("ParsePrice(%q) = %q, %+v, %v, want %q, %+v", tc.spec, model, price, err, tc.model, tc.price)
		}
	}
}

func TestPricesEstimate(t *testing.T) {
	prices := Prices{"gpt-5.1-codex": {Input: 1.25, Output: 10, CacheRead: 0.125, CacheWrite: 2}}
	tokens := TokenUsage{Input: 200_000, Output: 30_000, CacheRead: 1_000_000, CacheWrite: 10_000}
	// 0.25 + 0.30 + 0.125 + 0.02 dollars.
	if got, ok := prices.Estimate("gpt-5.1-codex", tokens); !ok || got != 695 {
		t.Errorf("Estimate = %d, %v, want 695, true", got, ok)
	}
	if got, ok := prices.Estimate("gpt-5.1-codex", TokenUsage{Input: 1}); !ok || got != 0 {
		t.Errorf("Estimate of one token = %d, %v, want 0, true: it rounds", got, ok)
	}
	for _, model := range []string{"", "o3"} {
		if got, ok := prices.Estimate(model, tokens); ok || got != 0 {
			t.Errorf("Estimate(%q) = %d, %v, want 0, false: no price", model, got, ok)
		}
	}
	if s := (Prices{"b": {1, 2, 0, 0}, "a": {0.5, 1, 0.1, 0}}).String(); s != "a=0.5,1,0.1,0 b=1,2,0,0" {
		t.Errorf("String = %q", s)
	}
}

// A run reported tokens and no cost: priced, it costs what its tokens do on
// its model and says it was estimated; a reported cost, a run without
// tokens and a model with no price are left alone (#58).
func TestRunStatePriced(t *testing.T) {
	prices := Prices{"gpt-5.1-codex": {Input: 1, Output: 10}}
	tokens := &TokenUsage{Input: 1_000_000, Output: 100_000}
	run := func(model string, res *RunResult) RunState {
		return RunState{Started: true, Done: true, Config: RunConfig{Harness: "codex", Model: model}, Result: res}
	}
	for _, tc := range []struct {
		name      string
		run       RunState
		milli     int64
		without   int32
		estimated bool
	}{
		{name: "tokens and a price: estimated", run: run("gpt-5.1-codex", &RunResult{Tokens: tokens}),
			milli: 2000, estimated: true},
		{name: "a reported cost stands", run: run("gpt-5.1-codex", &RunResult{Tokens: tokens, CostReported: true,
			CostMilliUSD: 1234}), milli: 1234},
		{name: "no price: without a cost", run: run("o3", &RunResult{Tokens: tokens}), without: 1},
		{name: "no model: without a cost", run: run("", &RunResult{Tokens: tokens}), without: 1},
		{name: "no tokens: without a cost", run: run("gpt-5.1-codex", &RunResult{}), without: 1},
		{name: "no result: without a cost", run: run("gpt-5.1-codex", nil), without: 1},
		{name: "not started: nothing", run: RunState{Config: RunConfig{Model: "gpt-5.1-codex"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := tc.run.Result
			var was RunResult
			if before != nil {
				was = *before
			}
			got := tc.run.Priced(prices)
			milli, without := got.Cost()
			if milli != tc.milli || without != tc.without {
				t.Errorf("Cost = %d, %d, want %d, %d", milli, without, tc.milli, tc.without)
			}
			estimated := got.Result != nil && got.Result.CostEstimated
			if estimated != tc.estimated {
				t.Errorf("CostEstimated = %v, want %v", estimated, tc.estimated)
			}
			if before != nil && (before.CostEstimated != was.CostEstimated || before.CostMilliUSD != was.CostMilliUSD) {
				t.Errorf("Priced changed the run it was given")
			}
			if rec, ok := got.Record(1, "", got.SuspendedAt); ok && (rec.CostEstimated != tc.estimated ||
				rec.CostMilliUSD != tc.milli) {
				t.Errorf("Record = cost %d estimated %v, want %d, %v", rec.CostMilliUSD, rec.CostEstimated,
					tc.milli, tc.estimated)
			}
		})
	}
}
