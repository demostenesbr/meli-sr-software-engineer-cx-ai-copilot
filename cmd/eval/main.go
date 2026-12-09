// Command eval runs the copilot against a labeled dataset and reports tool
// selection accuracy, outcome accuracy and answer checks. It exits non-zero
// below -min, so CI fails when a change regresses behavior.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"cxcopilot/internal/copilot"
	"cxcopilot/internal/domain"
	"cxcopilot/internal/tools"
)

type Case struct {
	ID             string `json:"id"`
	Message        string `json:"message"`
	Role           string `json:"role"`
	ExpectTool     string `json:"expect_tool"`   // "" = no tool call expected
	ExpectStatus   string `json:"expect_status"` // ok | confirmation_required | error | none
	ExpectContains string `json:"expect_contains,omitempty"`
}

func main() {
	file := flag.String("cases", "evals/cases.json", "path to eval cases")
	min := flag.Float64("min", 1.0, "minimum pass rate (0..1)")
	flag.Parse()

	raw, err := os.ReadFile(*file)
	if err != nil {
		fatal(err)
	}
	var cases []Case
	if err := json.Unmarshal(raw, &cases); err != nil {
		fatal(err)
	}

	var passed, toolOK int
	for _, c := range cases {
		reg := tools.NewDefault(domain.NewSeeded()) // fresh state per case
		orch := &copilot.Orchestrator{Planner: copilot.MockPlanner{}, Registry: reg}
		role := tools.RoleAgent
		if c.Role == "supervisor" {
			role = tools.RoleSupervisor
		}
		reply, err := orch.Run(context.Background(), tools.Caller{UserID: "eval", Role: role}, c.Message)

		var problems []string
		if err != nil {
			problems = append(problems, "run error: "+err.Error())
		} else {
			gotTool, gotStatus := "", "none"
			if len(reply.Steps) > 0 {
				gotTool, gotStatus = reply.Steps[0].Tool, reply.Steps[0].Status
			}
			if gotTool == c.ExpectTool {
				toolOK++
			} else {
				problems = append(problems, fmt.Sprintf("tool: want %q got %q", c.ExpectTool, gotTool))
			}
			if gotStatus != c.ExpectStatus {
				problems = append(problems, fmt.Sprintf("status: want %s got %s", c.ExpectStatus, gotStatus))
			}
			if c.ExpectContains != "" && !strings.Contains(strings.ToLower(reply.Text), strings.ToLower(c.ExpectContains)) {
				problems = append(problems, fmt.Sprintf("text missing %q (got %q)", c.ExpectContains, reply.Text))
			}
		}
		if len(problems) == 0 {
			passed++
			fmt.Printf("PASS  %-28s\n", c.ID)
		} else {
			fmt.Printf("FAIL  %-28s %s\n", c.ID, strings.Join(problems, "; "))
		}
	}

	n := float64(len(cases))
	rate := float64(passed) / n
	fmt.Printf("\ncases: %d | pass rate: %.0f%% | tool selection accuracy: %.0f%%\n", len(cases), rate*100, float64(toolOK)/n*100)
	if rate < *min {
		fmt.Fprintf(os.Stderr, "pass rate %.2f below threshold %.2f\n", rate, *min)
		os.Exit(1)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(2)
}
