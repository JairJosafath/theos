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
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Price is what a model's tokens cost, in US dollars per million tokens of
// each kind (docs/plans/harnesses.md, decision 7).
type Price struct {
	Input      float64
	Output     float64
	CacheRead  float64
	CacheWrite float64
}

// Prices are the prices the manager was given, by model name. A model with
// no entry has no price. There are no built-in prices: they change, and a
// wrong number is worse than none.
type Prices map[string]Price

// modelName is what a price's model may be called: an Agent's spec.model.
var modelName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@-]*$`)

// ParsePrice parses a --model-price flag,
// <model>=<input>,<output>,<cache read>,<cache write>, each in US dollars per
// million tokens. The cache prices may be left out, and are then 0.
func ParsePrice(spec string) (string, Price, error) {
	name, raw, ok := strings.Cut(spec, "=")
	if !ok || !modelName.MatchString(name) {
		return "", Price{}, fmt.Errorf("%q: want <model>=<input>,<output>[,<cache read>,<cache write>]", spec)
	}
	parts := strings.Split(raw, ",")
	if len(parts) != 2 && len(parts) != 4 {
		return "", Price{}, fmt.Errorf("model %s: %q: want 2 or 4 prices, input, output, cache read and cache write, "+
			"in US dollars per million tokens", name, raw)
	}
	var values [4]float64
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || v < 0 || math.IsInf(v, 0) || math.IsNaN(v) {
			return "", Price{}, fmt.Errorf("model %s: %q is not a price of 0 or more US dollars", name, p)
		}
		values[i] = v
	}
	return name, Price{Input: values[0], Output: values[1], CacheRead: values[2], CacheWrite: values[3]}, nil
}

// String writes prices as their --model-price flags would, sorted by model.
func (p Prices) String() string {
	names := make([]string, 0, len(p))
	for name := range p {
		names = append(names, name)
	}
	slices.Sort(names)
	specs := make([]string, len(names))
	for i, name := range names {
		pr := p[name]
		specs[i] = fmt.Sprintf("%s=%g,%g,%g,%g", name, pr.Input, pr.Output, pr.CacheRead, pr.CacheWrite)
	}
	return strings.Join(specs, " ")
}

// Estimate is what tokens cost on model, in thousandths of a US dollar,
// rounded to the nearest, and false when model has no price.
func (p Prices) Estimate(model string, tokens TokenUsage) (int64, bool) {
	price, ok := p[model]
	if model == "" || !ok {
		return 0, false
	}
	// Dollars per million tokens is thousandths of a dollar per thousand.
	milli := (float64(tokens.Input)*price.Input + float64(tokens.Output)*price.Output +
		float64(tokens.CacheRead)*price.CacheRead + float64(tokens.CacheWrite)*price.CacheWrite) / 1000
	return int64(math.Round(milli)), true
}

// Priced is s with a cost worked out from its tokens when its agent reported
// tokens and no cost and the model it ran on has a price; the result says so
// (RunResult.CostEstimated). Any other run is s as it was: a reported cost
// stands, and a run with no tokens or no price stays one without a cost.
func (s RunState) Priced(p Prices) RunState {
	if !s.Started || s.Result == nil || s.Result.CostReported || s.Result.Tokens == nil {
		return s
	}
	milli, ok := p.Estimate(s.Config.Model, *s.Result.Tokens)
	if !ok {
		return s
	}
	res := *s.Result
	res.CostMilliUSD, res.CostReported, res.CostEstimated = milli, true, true
	s.Result = &res
	return s
}
