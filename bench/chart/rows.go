package main

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Reads lines of "<project> <seconds> <MiB> <comparisons> <differences> <files>" as one row for each project, in the order they first come.
func rowsOf(text string) ([]row, error) {
	var order []string
	times := map[string][]float64{}
	memories := map[string][]float64{}
	sizes := map[string][3]int{}
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\r\n")
		fields := strings.Fields(line)
		if len(fields) != 6 {
			return nil, fmt.Errorf("chart: each line is <project> <seconds> <MiB> <comparisons> <differences> <files>, not %q", line)
		}
		seconds, timeErr := strconv.ParseFloat(fields[1], 64)
		mib, memoryErr := strconv.ParseFloat(fields[2], 64)
		compared, comparedErr := strconv.Atoi(fields[3])
		differing, differingErr := strconv.Atoi(fields[4])
		listed, listedErr := strconv.Atoi(fields[5])
		if errors.Join(timeErr, memoryErr, comparedErr, differingErr, listedErr) != nil {
			return nil, fmt.Errorf("chart: every field after the project is a number in %q", line)
		}
		name := fields[0]
		if !slices.Contains(order, name) {
			order = append(order, name)
		}
		times[name] = append(times[name], seconds*1000)
		memories[name] = append(memories[name], mib)
		sizes[name] = [3]int{compared, differing, listed}
	}
	if len(order) == 0 {
		return nil, errors.New("chart: the input holds no runs")
	}
	rows := make([]row, len(order))
	for index, name := range order {
		size := sizes[name]
		rows[index] = row{Project: name, Comparisons: size[0], Differences: size[1], Files: size[2], Time: spreadOf(times[name]), Memory: spreadOf(memories[name])}
	}
	return rows, nil
}
