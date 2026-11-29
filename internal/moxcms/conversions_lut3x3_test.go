// Copyright (c) Radzivon Bartoshyk. All rights reserved.
//
// Use of this source code is governed by the BSD-3-Clause or Apache-2.0
// license that can be found in the LICENSE.md and LICENSE-APACHE.md files.

// This file ports the tests of moxcms src/conversions/lut3x3.rs.

package moxcms

import "testing"

// makeTestLut3x3Data is make_test_lut3x3_data in moxcms
// src/conversions/lut3x3.rs. Its matrix is not symmetric and not diagonal,
// and its terms off the diagonal are both positive and negative. Its tables
// and its CLUT map each value to itself.
func makeTestLut3x3Data() *LutDataType {
	clut := make(LutStore16, 0, 24)
	for r := range 2 {
		for g := range 2 {
			for b := range 2 {
				clut = append(clut, uint16(r*65535), uint16(g*65535), uint16(b*65535))
			}
		}
	}
	return &LutDataType{
		NumInputChannels:  3,
		NumOutputChannels: 3,
		NumClutGridPoints: 2,
		Matrix: Matrix3d{V: [3][3]float64{
			{1.2, -0.2, 0.1},
			{-0.1, 1.1, 0.2},
			{0.05, -0.15, 1.05},
		}},
		NumInputTableEntries:  2,
		NumOutputTableEntries: 2,
		InputTable:            LutStore16{0, 65535, 0, 65535, 0, 65535},
		ClutTable:             clut,
		OutputTable:           LutStore16{0, 65535, 0, 65535, 0, 65535},
		LutType:               LutTypeLut16,
	}
}

func TestLut3x3MatrixApplication(t *testing.T) {
	lutData := makeTestLut3x3Data()
	for _, tt := range []struct {
		name       string
		pcs        DataColorSpace
		isInputPcs bool
		src, want  [3]float32
	}{
		// M * [0.4, 0.5, 0.6] = [0.44, 0.63, 0.575].
		{"in range", DataColorSpaceXyz, true, [3]float32{0.4, 0.5, 0.6}, [3]float32{0.44, 0.63, 0.575}},
		// M * [0.1, 0.9, 0.1] = [-0.05, 1, -0.025], clamped to [0, 1, 0].
		{"lower clamp", DataColorSpaceXyz, true, [3]float32{0.1, 0.9, 0.1}, [3]float32{0, 1, 0}},
		// M * [0.9, 0.1, 0.8] = [1.14, 0.18, 0.87], clamped to [1, 0.18, 0.87].
		{"upper clamp", DataColorSpaceXyz, true, [3]float32{0.9, 0.1, 0.8}, [3]float32{1, 0.18, 0.87}},
		// A PCS of Lab takes no matrix.
		{"lab", DataColorSpaceLab, true, [3]float32{0.4, 0.5, 0.6}, [3]float32{0.4, 0.5, 0.6}},
		// A LUT that does not take the PCS takes no matrix.
		{"not pcs", DataColorSpaceXyz, false, [3]float32{0.4, 0.5, 0.6}, [3]float32{0.4, 0.5, 0.6}},
	} {
		stage, err := stageLut3x3(lutData, DefaultTransformOptions(), tt.pcs, tt.isInputPcs)
		if err != nil {
			t.Fatal(err)
		}
		var dst [3]float32
		if err := stage.Transform(tt.src[:], dst[:]); err != nil {
			t.Fatal(err)
		}
		for i := range dst {
			if absF32(dst[i]-tt.want[i]) >= 1e-4 {
				t.Errorf("%s: got %v, want %v", tt.name, dst, tt.want)
				break
			}
		}
	}
}
