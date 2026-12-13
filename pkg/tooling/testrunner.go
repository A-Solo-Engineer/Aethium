package tooling

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"aethium/pkg/engine"
)

// TestCaseResult represents the outcome of a single test file or function.
type TestCaseResult struct {
	File     string
	Name     string
	Passed   bool
	Duration time.Duration
	Error    error
}

// TestSummary aggregates test run outcomes.
type TestSummary struct {
	Total    int
	Passed   int
	Failed   int
	Duration time.Duration
	Results  []TestCaseResult
}

// DiscoverTests searches for Aethium test files (*_test.aeth or test_*.aeth) in root.
func DiscoverTests(root, filter string) ([]string, error) {
	var testFiles []string

	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}

	if !info.IsDir() {
		if strings.HasSuffix(root, ".aeth") {
			return []string{root}, nil
		}
		return nil, fmt.Errorf("file %s is not an .aeth file", root)
	}

	err = filepath.Walk(root, func(path string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if fi.IsDir() {
			if fi.Name() == ".git" || fi.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		base := fi.Name()
		if (strings.HasSuffix(base, "_test.aeth") || strings.HasPrefix(base, "test_")) && strings.HasSuffix(base, ".aeth") {
			if filter == "" || strings.Contains(base, filter) {
				testFiles = append(testFiles, path)
			}
		}
		return nil
	})

	return testFiles, err
}

// RunTests executes a list of test files and generates a TestSummary.
func RunTests(files []string, verbose bool) (*TestSummary, error) {
	start := time.Now()
	summary := &TestSummary{
		Total:   len(files),
		Results: make([]TestCaseResult, 0, len(files)),
	}

	for _, file := range files {
		testStart := time.Now()
		content, err := os.ReadFile(file)
		if err != nil {
			summary.Failed++
			summary.Results = append(summary.Results, TestCaseResult{
				File:     file,
				Name:     filepath.Base(file),
				Passed:   false,
				Duration: time.Since(testStart),
				Error:    fmt.Errorf("failed to read file: %w", err),
			})
			continue
		}

		eng := engine.NewEngine()
		_, execErr := eng.Execute(filepath.Base(file), string(content))
		drainErrs := eng.WaitAndDrainGoroutineErrors()

		var finalErr error
		if execErr != nil {
			finalErr = execErr
		} else if len(drainErrs) > 0 {
			finalErr = fmt.Errorf("goroutine error: %v", drainErrs[0])
		}

		duration := time.Since(testStart)
		if finalErr == nil {
			summary.Passed++
			summary.Results = append(summary.Results, TestCaseResult{
				File:     file,
				Name:     filepath.Base(file),
				Passed:   true,
				Duration: duration,
			})
			if verbose {
				fmt.Printf("PASS: %s (%v)\n", file, duration)
			}
		} else {
			summary.Failed++
			summary.Results = append(summary.Results, TestCaseResult{
				File:     file,
				Name:     filepath.Base(file),
				Passed:   false,
				Duration: duration,
				Error:    finalErr,
			})
			if verbose {
				fmt.Printf("FAIL: %s (%v): %v\n", file, duration, finalErr)
			}
		}
	}

	summary.Duration = time.Since(start)
	return summary, nil
}
