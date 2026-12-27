package main

// peaks measures as often as the warmup and the runs ask, and gives the peak KiB of each run after the warmup.
func peaks(runs int, peak func() (float64, error)) ([]float64, error) {
	var kib []float64
	for i := range runs + warmup {
		one, err := peak()
		if err != nil {
			return nil, err
		}
		if i >= warmup {
			kib = append(kib, one)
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
