package indexer

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestIndexerEngine(t *testing.T) {
	tempDir := t.TempDir()

	// Create sample Go file
	goCode := `package main

import "fmt"

type Server struct {
	Port int
}

func (s *Server) Start() error {
	fmt.Println("Starting server")
	return nil
}

func main() {
	s := &Server{Port: 8080}
	s.Start()
}
`
	if err := os.WriteFile(filepath.Join(tempDir, "main.go"), []byte(goCode), 0644); err != nil {
		t.Fatalf("failed to write main.go: %v", err)
	}

	// Create sample JS file
	jsCode := `
import { helper } from './helper';

export function processData(input) {
	helper(input);
	return input * 2;
}
`
	if err := os.WriteFile(filepath.Join(tempDir, "index.js"), []byte(jsCode), 0644); err != nil {
		t.Fatalf("failed to write index.js: %v", err)
	}

	// Create sample Python file
	pyCode := `
import os

class Worker:
    def execute(self, task):
        print(task)

def run():
    w = Worker()
    w.execute("sample")
`
	if err := os.WriteFile(filepath.Join(tempDir, "app.py"), []byte(pyCode), 0644); err != nil {
		t.Fatalf("failed to write app.py: %v", err)
	}

	// Create sample PHP file
	phpCode := `<?php
namespace App\Services;

class PaymentService {
    public function processPayment($amount) {
        return true;
    }
}
`
	if err := os.WriteFile(filepath.Join(tempDir, "Payment.php"), []byte(phpCode), 0644); err != nil {
		t.Fatalf("failed to write Payment.php: %v", err)
	}

	// Create sample Kotlin file
	ktCode := `package com.app

class UserManager {
    fun fetchUser(id: String): String {
        return "User"
    }
}
`
	if err := os.WriteFile(filepath.Join(tempDir, "User.kt"), []byte(ktCode), 0644); err != nil {
		t.Fatalf("failed to write User.kt: %v", err)
	}

	// Create sample C++ file
	cppCode := `#include <iostream>

class Engine {
public:
    void ignite() {
        std::cout << "Ignited\n";
    }
};
`
	if err := os.WriteFile(filepath.Join(tempDir, "engine.cpp"), []byte(cppCode), 0644); err != nil {
		t.Fatalf("failed to write engine.cpp: %v", err)
	}

	// Create sample Rust file
	rsCode := `use std::io;

pub struct Config {
    pub port: u16,
}

impl Config {
    pub fn new() -> Self {
        Config { port: 8080 }
    }
}
`
	if err := os.WriteFile(filepath.Join(tempDir, "main.rs"), []byte(rsCode), 0644); err != nil {
		t.Fatalf("failed to write main.rs: %v", err)
	}

	eng, err := NewEngine(tempDir)
	if err != nil {
		t.Fatalf("NewEngine failed: %v", err)
	}
	defer eng.Close()

	ctx := context.Background()
	var progressCount int
	err = eng.IndexAll(ctx, func(current, total int, file string) {
		progressCount++
	})
	if err != nil {
		t.Fatalf("IndexAll failed: %v", err)
	}
	if progressCount == 0 {
		t.Errorf("expected progress calls, got 0")
	}

	// 1. Search symbols
	syms, err := eng.SearchSymbols(ctx, "Start", "", "", 10)
	if err != nil {
		t.Fatalf("SearchSymbols failed: %v", err)
	}
	if len(syms) == 0 {
		t.Errorf("expected to find symbol 'Start', got 0")
	} else if syms[0].Kind != KindMethod {
		t.Errorf("expected KindMethod for Start, got %s", syms[0].Kind)
	}

	// Check JS symbol
	jsSyms, err := eng.SearchSymbols(ctx, "processData", "", "", 10)
	if err != nil {
		t.Fatalf("SearchSymbols failed: %v", err)
	}
	if len(jsSyms) == 0 {
		t.Errorf("expected to find symbol 'processData', got 0")
	}

	// Check Python symbol
	pySyms, err := eng.SearchSymbols(ctx, "Worker", "", "", 10)
	if err != nil {
		t.Fatalf("SearchSymbols failed: %v", err)
	}
	if len(pySyms) == 0 {
		t.Errorf("expected to find symbol 'Worker', got 0")
	}

	// Check PHP symbol
	phpSyms, err := eng.SearchSymbols(ctx, "PaymentService", "", "", 10)
	if err != nil {
		t.Fatalf("SearchSymbols failed: %v", err)
	}
	if len(phpSyms) == 0 {
		t.Errorf("expected to find symbol 'PaymentService', got 0")
	}

	// Check Kotlin symbol
	ktSyms, err := eng.SearchSymbols(ctx, "UserManager", "", "", 10)
	if err != nil {
		t.Fatalf("SearchSymbols failed: %v", err)
	}
	if len(ktSyms) == 0 {
		t.Errorf("expected to find symbol 'UserManager', got 0")
	}

	// Check C++ symbol
	cppSyms, err := eng.SearchSymbols(ctx, "Engine", "", "", 10)
	if err != nil {
		t.Fatalf("SearchSymbols failed: %v", err)
	}
	if len(cppSyms) == 0 {
		t.Errorf("expected to find symbol 'Engine', got 0")
	}

	// Check Rust symbol
	rsSyms, err := eng.SearchSymbols(ctx, "Config", "", "", 10)
	if err != nil {
		t.Fatalf("SearchSymbols failed: %v", err)
	}
	if len(rsSyms) == 0 {
		t.Errorf("expected to find symbol 'Config', got 0")
	}

	// 2. Usages
	usages, err := eng.FindUsages(ctx, "Server", 10)
	if err != nil {
		t.Fatalf("FindUsages failed: %v", err)
	}
	if len(usages) == 0 {
		t.Errorf("expected usages for Server, got 0")
	}

	// 3. Callers
	callers, err := eng.GetCallers(ctx, "Start", 10)
	if err != nil {
		t.Fatalf("GetCallers failed: %v", err)
	}
	if len(callers) == 0 {
		t.Errorf("expected callers for Start, got 0")
	}

	// 4. Dependents
	deps, err := eng.GetDependents(ctx, "fmt", 10)
	if err != nil {
		t.Fatalf("GetDependents failed: %v", err)
	}
	if len(deps) == 0 {
		t.Errorf("expected dependents on fmt, got 0")
	}

	// 5. Text search
	matches, err := eng.SearchText(ctx, "Starting server", 10)
	if err != nil {
		t.Fatalf("SearchText failed: %v", err)
	}
	if len(matches) == 0 {
		t.Errorf("expected text search match for 'Starting server', got 0")
	}
}

func TestDeclineMarker(t *testing.T) {
	tempDir := t.TempDir()

	if IsDeclined(tempDir) {
		t.Errorf("expected IsDeclined to be false initially")
	}

	if err := SetDeclined(tempDir, true); err != nil {
		t.Fatalf("SetDeclined(true) failed: %v", err)
	}

	if !IsDeclined(tempDir) {
		t.Errorf("expected IsDeclined to be true after SetDeclined(true)")
	}

	// Verify .no_index file exists
	marker := DeclinedMarkerPath(tempDir)
	if _, err := os.Stat(marker); err != nil {
		t.Errorf("expected marker file %s to exist: %v", marker, err)
	}

	if err := SetDeclined(tempDir, false); err != nil {
		t.Fatalf("SetDeclined(false) failed: %v", err)
	}

	if IsDeclined(tempDir) {
		t.Errorf("expected IsDeclined to be false after SetDeclined(false)")
	}
}

func TestSyncFile(t *testing.T) {
	tempDir := t.TempDir()

	goFile := filepath.Join(tempDir, "calc.go")
	if err := os.WriteFile(goFile, []byte("package calc\n\nfunc Add(a, b int) int { return a + b }\n"), 0644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	eng, err := NewEngine(tempDir)
	if err != nil {
		t.Fatalf("NewEngine failed: %v", err)
	}
	defer eng.Close()
	SetDefault(eng)

	ctx := context.Background()
	if err := eng.IndexAll(ctx, nil); err != nil {
		t.Fatalf("IndexAll failed: %v", err)
	}

	// Verify Add symbol exists
	syms, err := eng.SearchSymbols(ctx, "Add", "", "", 10)
	if err != nil || len(syms) == 0 {
		t.Fatalf("expected Add symbol: %v", err)
	}

	// Now modify file on disk with Sub function
	if err := os.WriteFile(goFile, []byte("package calc\n\nfunc Add(a, b int) int { return a + b }\nfunc Sub(a, b int) int { return a - b }\n"), 0644); err != nil {
		t.Fatalf("WriteFile update failed: %v", err)
	}

	// Sync file directly
	if err := eng.IndexFile(ctx, "calc.go"); err != nil {
		t.Fatalf("IndexFile failed: %v", err)
	}

	subSyms, err := eng.SearchSymbols(ctx, "Sub", "", "", 10)
	if err != nil || len(subSyms) == 0 {
		t.Fatalf("expected Sub symbol after index sync: %v", err)
	}
}
