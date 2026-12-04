// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Andrea Casali

package mysql

import (
	"bytes"
	"strings"
	"testing"
)

func TestClean(t *testing.T) {
	in := "-- dump\n" +
		"CREATE DATABASE /*!32312 IF NOT EXISTS*/ `shop` /*!40100 DEFAULT CHARACTER SET utf8mb4 */;\n" +
		"USE `shop`;\n" +
		"/*!50013 DEFINER=`root`@`localhost` SQL SECURITY DEFINER */\n" +
		"CREATE DEFINER=`admin`@`%` TRIGGER t BEFORE INSERT ON x FOR EACH ROW SET NEW.a = 1;\n" +
		"INSERT INTO `x` VALUES ('USE `shop`; DEFINER is text, not a clause'," + strings.Repeat("'a',", 300000) + "'z');\n" +
		"last line without newline"
	var out bytes.Buffer
	if err := Clean(strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, gone := range []string{"CREATE DATABASE", "USE `shop`;\n", "DEFINER=`root`", "DEFINER=`admin`"} {
		if strings.Contains(got, gone) {
			t.Errorf("still has %q", gone)
		}
	}
	for _, kept := range []string{"/*!50013 SQL SECURITY DEFINER */", "CREATE TRIGGER t", "DEFINER is text", "last line without newline", "'z');"} {
		if !strings.Contains(got, kept) {
			t.Errorf("lost %q", kept)
		}
	}
}

func TestOptionFile(t *testing.T) {
	got := Server{User: "root", Password: `p"w\`, Socket: "/Applications/MAMP/tmp/mysql/mysql.sock"}.optionFile()
	if !strings.Contains(got, `password="p\"w\\"`) || !strings.Contains(got, "protocol=SOCKET") {
		t.Fatalf("option file:\n%s", got)
	}
	if got := (Server{User: "root", Host: "localhost"}).optionFile(); !strings.Contains(got, `host="127.0.0.1"`) || !strings.Contains(got, "port=3306") {
		t.Fatalf("TCP option file:\n%s", got)
	}
}

// A dump from MySQL 8.4 sent to an older server (Aruba's refused
// utf8mb4_unicode_520_ci): table definitions change, rows never do.
func TestCompat(t *testing.T) {
	in := "SET NAMES utf8mb4;\n" +
		"CREATE TABLE `a` (\n" +
		"  `x` varchar(10) COLLATE utf8mb4_unicode_520_ci DEFAULT NULL,\n" +
		"  `y` text CHARACTER SET utf8mb3 COLLATE utf8mb3_general_ci,\n" +
		"  `z` text COLLATE utf8mb4_0900_ai_ci,\n" +
		"  `w` varbinary(5) COLLATE utf8mb4_0900_bin\n" +
		") ENGINE=InnoDB DEFAULT CHARSET=utf8mb3;\n" +
		"INSERT INTO `a` VALUES ('utf8mb4_unicode_520_ci and utf8mb3 are words in a post');\n" +
		"CREATE TABLE `b` (`v` int) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_520_ci;\n"
	tests := []struct {
		name       string
		known      []string
		want, gone []string
	}{
		{"MySQL 5.5-like", []string{"utf8mb4"},
			[]string{"COLLATE utf8mb4_unicode_ci DEFAULT", "CHARACTER SET utf8 COLLATE utf8_general_ci", "`z` text COLLATE utf8mb4_unicode_ci", "COLLATE utf8mb4_bin", "CHARSET=utf8;", "COLLATE=utf8mb4_unicode_ci;"},
			[]string{"utf8mb3 COLLATE", "_0900_", "CHARSET=utf8mb3"}},
		{"MySQL 5.7-like", []string{"utf8mb4", "utf8mb4_unicode_520_ci"},
			[]string{"`z` text COLLATE utf8mb4_unicode_520_ci", "COLLATE utf8mb4_unicode_520_ci DEFAULT", "CHARSET=utf8;"},
			[]string{"_0900_"}},
		{"MySQL 8", []string{"utf8mb4", "utf8mb3", "utf8mb4_unicode_520_ci", "utf8mb4_0900_ai_ci"},
			[]string{"utf8mb4_0900_ai_ci", "CHARSET=utf8mb3;"}, nil},
		{"unknown server", nil, []string{"utf8mb4_0900_ai_ci", "CHARSET=utf8mb3;"}, nil},
	}
	for _, tt := range tests {
		var out bytes.Buffer
		if err := Compat(strings.NewReader(in), &out, tt.known); err != nil {
			t.Fatal(err)
		}
		got := out.String()
		for _, w := range tt.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: lacks %q in\n%s", tt.name, w, got)
			}
		}
		for _, g := range tt.gone {
			if strings.Contains(got, g) {
				t.Errorf("%s: still has %q", tt.name, g)
			}
		}
		if !strings.Contains(got, "('utf8mb4_unicode_520_ci and utf8mb3 are words in a post')") {
			t.Errorf("%s: a row changed", tt.name)
		}
	}
}
