package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"text/tabwriter"

	"stile/internal/daemon"
)

const HunksUsage = "hunks [--json] [--commit <ref>]"

func hunkWhere(hunk daemon.HunkInfo) string {
	start, count, suffix := hunk.NewStart, hunk.NewCount, ""
	if count == 0 {
		start, count, suffix = hunk.OldStart, hunk.OldCount, " (removed)"
	}
	if count <= 1 {
		return fmt.Sprintf("%s:%d%s", hunk.File, start, suffix)
	}
	return fmt.Sprintf("%s:%d-%d%s", hunk.File, start, start+count-1, suffix)
}

func yesOrNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}

func printReport(report daemon.HunkReport, asJSON bool) error {
	if asJSON {
		return json.NewEncoder(os.Stdout).Encode(report)
	}
	fmt.Printf("commit:  %s %s\n", report.Commit.ID[:7], report.Commit.Subject)
	if len(report.Hunks) == 0 {
		fmt.Println("hunks:   none (this commit changes no lines that can be shown as hunks)")
	} else if err := printHunks(report.Hunks); err != nil {
		return err
	}
	if len(report.FileChanges) == 0 {
		return nil
	}
	fmt.Printf("\nfile changes: %d (they take no why)\n\n", len(report.FileChanges))
	table := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "file\taccepted\treason")
	for _, change := range report.FileChanges {
		fmt.Fprintf(table, "%s\t%s\t%s\n", change.File, yesOrNo(change.Accepted), change.Reason)
	}
	return table.Flush()
}

func printHunks(hunks []daemon.HunkInfo) error {
	missing := 0
	for _, hunk := range hunks {
		if hunk.Why == "" {
			missing++
		}
	}
	fmt.Printf("hunks:   %d, %d without a why\n\n", len(hunks), missing)

	table := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "id\twhere\tchange\twhy\torder\taccepted\tfirst changed line\theading")
	for _, hunk := range hunks {
		order := "-"
		if hunk.Order > 0 {
			order = strconv.Itoa(hunk.Order)
		}
		fmt.Fprintf(table, "%s\t%s\t+%d -%d\t%s\t%s\t%s\t%s\t%s\n", hunk.ID, hunkWhere(hunk), hunk.Added, hunk.Removed, yesOrNo(hunk.Why != ""), order, yesOrNo(hunk.Accepted), hunk.Preview, hunk.Heading)
	}
	return table.Flush()
}

func Hunks(args []string) int {
	flags := newFlags("hunks")
	asJSON := flags.Bool("json", false, "")
	ref := flags.String("commit", "", "")
	if err := flags.Parse(args); err != nil {
		return usageError("hunks", HunksUsage, err.Error())
	}
	if flags.NArg() != 0 {
		return usageError("hunks", HunksUsage, fmt.Sprintf("takes no arguments, got %q", flags.Arg(0)))
	}

	ws, err := openWorkspace()
	if err != nil {
		return failure("hunks", err)
	}
	session, err := ws.sessionHere()
	if err != nil {
		return failure("hunks", err)
	}
	report, err := ws.info.Hunks(ws.project.ID, session.ID, *ref)
	if err != nil {
		return failure("hunks", err)
	}
	if err := printReport(report, *asJSON); err != nil {
		return failure("hunks", err)
	}
	return 0
}
