package main

import "path/filepath"

// peaks gives the peak KiB of each run after the warmup.
func peaks(runs int, gnuTime, work, project string, r *row) ([]float64, error) {
	file := filepath.Join(work, "peak")
	var kib []float64
	for i := range runs + warmup {
		peak, err := peakOf(gnuTime, file, project, r)
		if err != nil {
			return nil, err
		}
		if i >= warmup {
			kib = append(kib, peak)
		}
	}
	return kib, nil
}

// peakOf gives the peak KiB of one run, which must end as the timed runs did.
func peakOf(gnuTime, file, project string, r *row) (float64, error) {
	code, err := measure(gnuTime, file, project, r.command)
	if err != nil {
		return 0, err
	}
	if err := r.endsAsTimed(code); err != nil {
		return 0, err
	}
	text, err := takeFile(file)
	if err != nil {
		return 0, err
	}
	return kibOf(text)
}
