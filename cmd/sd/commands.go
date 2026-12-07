package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"text/tabwriter"

	"github.com/skillx/skilldeck/internal/core"
	"github.com/skillx/skilldeck/internal/core/discovery"
	"github.com/skillx/skilldeck/internal/core/doctor"
	"github.com/skillx/skilldeck/internal/core/store"
	mcpserver "github.com/skillx/skilldeck/internal/mcp"
	"github.com/skillx/skilldeck/internal/metaskill"
	"github.com/spf13/cobra"
)

func newListCmd(app *appContext) *cobra.Command {
	var agentID, workspace, sourceType string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List managed skills and active projections",
		RunE: func(cmd *cobra.Command, _ []string) error {
			mgr, err := app.manager()
			if err != nil {
				return err
			}
			skills, err := mgr.ListSkills(core.ListFilter{
				AgentID:    agentID,
				Workspace:  workspace,
				SourceType: store.SourceType(sourceType),
			})
			if err != nil {
				return err
			}
			if app.jsonOut {
				return app.writeJSON(map[string]any{
					"count":  len(skills),
					"skills": skills,
				})
			}
			if len(skills) == 0 {
				fmt.Fprintln(app.stdout, "No managed skills. Run `sd add <url|path>`, `sd scan`, or `sd scaffold <name>`.")
				return nil
			}
			renderSkillTable(app, skills)
			return nil
		},
	}
	cmd.Flags().StringVar(&agentID, "agent", "", "Filter by agent ID (e.g. claude-code, cursor)")
	cmd.Flags().StringVar(&workspace, "workspace", "", "Filter by workspace path")
	cmd.Flags().StringVar(&sourceType, "source", "", "Filter by source type (git, local-adopted, local-tracked, scaffolded)")
	return cmd
}

func newSearchCmd(app *appContext) *cobra.Command {
	return &cobra.Command{
		Use:   "search <query>",
		Short: "Search managed skills by name, description, tags, or instructions",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			mgr, err := app.manager()
			if err != nil {
				return err
			}
			skills, err := mgr.SearchSkills(args[0])
			if err != nil {
				return err
			}
			if app.jsonOut {
				return app.writeJSON(map[string]any{
					"query":  args[0],
					"count":  len(skills),
					"skills": skills,
				})
			}
			if len(skills) == 0 {
				fmt.Fprintf(app.stdout, "No skills matched %q.\n", args[0])
				return nil
			}
			renderSkillTable(app, skills)
			return nil
		},
	}
}

func newInspectCmd(app *appContext) *cobra.Command {
	var filePath string
	cmd := &cobra.Command{
		Use:   "inspect <id>",
		Short: "Inspect metadata, projections, validation issues, and files of a managed skill",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			mgr, err := app.manager()
			if err != nil {
				return err
			}
			if filePath != "" {
				fc, err := mgr.ReadSkillFile(args[0], filePath)
				if err != nil {
					return err
				}
				if app.jsonOut {
					return app.writeJSON(fc)
				}
				fmt.Fprint(app.stdout, fc.Content)
				return nil
			}

			detail, err := mgr.InspectSkill(args[0])
			if err != nil {
				return err
			}
			if app.jsonOut {
				return app.writeJSON(detail)
			}
			fmt.Fprintf(app.stdout, "%s (%s)\n", app.style("1", detail.Name), detail.ID)
			if detail.Description != "" {
				fmt.Fprintf(app.stdout, "Description: %s\n", detail.Description)
			}
			fmt.Fprintf(app.stdout, "Source:      %s\n", detail.SourceType)
			if detail.SourceURL != "" {
				fmt.Fprintf(app.stdout, "URL:         %s\n", detail.SourceURL)
			}
			fmt.Fprintf(app.stdout, "Directory:   %s\n", detail.SkillDir)
			fmt.Fprintf(app.stdout, "Hash:        %s\n", detail.ContentHash)
			fmt.Fprintf(app.stdout, "Projections: %d\n", len(detail.Projections))
			for _, p := range detail.Projections {
				fmt.Fprintf(app.stdout, "  - [%s] %s (%s) -> %s\n", p.Status, p.TargetID, p.Mode, p.TargetPath)
			}
			if len(detail.Issues) > 0 {
				fmt.Fprintf(app.stdout, "Validation issues: %d\n", len(detail.Issues))
				for _, iss := range detail.Issues {
					fmt.Fprintf(app.stdout, "  - [%s] %s: %s\n", iss.Severity, iss.Code, iss.Message)
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&filePath, "file", "", "Read and print a specific relative file inside the skill directory")
	return cmd
}

func newAddCmd(app *appContext) *cobra.Command {
	var selected, targets []string
	var overwrite, preferCopy bool
	cmd := &cobra.Command{
		Use:   "add <url|path>",
		Short: "Install one or more skills from a GitHub URL, git repository, or local directory",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			mgr, err := app.manager()
			if err != nil {
				return err
			}
			res, err := mgr.Add(cmd.Context(), core.AddRequest{
				Source:      args[0],
				SelectedIDs: selected,
				Targets:     targets,
				Overwrite:   overwrite,
				PreferCopy:  preferCopy,
			})
			if err != nil {
				return err
			}
			if app.jsonOut {
				return app.writeJSON(res)
			}
			fmt.Fprintf(app.stdout, "Installed %d skill(s) via %s:\n", len(res.Installed), res.Method)
			for _, sv := range res.Installed {
				fmt.Fprintf(app.stdout, "  + %s (%s)\n", app.style("32;1", sv.ID), sv.SkillDir)
			}
			return nil
		},
	}
	cmd.Flags().StringSliceVar(&selected, "skill", nil, "Specific skill IDs to install from a multi-skill repository")
	cmd.Flags().StringSliceVarP(&targets, "target", "t", nil, "Agent IDs or workspace paths to project immediately")
	cmd.Flags().BoolVar(&overwrite, "overwrite", false, "Overwrite existing skill in canonical store")
	cmd.Flags().BoolVar(&preferCopy, "copy", false, "Use copy mode instead of symlink/junction for projections")
	return cmd
}

func newAdoptCmd(app *appContext) *cobra.Command {
	var all, preferCopy, allowRename bool
	var customID string
	cmd := &cobra.Command{
		Use:   "adopt [path]",
		Short: "Adopt unmanaged skill(s) into the canonical store and replace with a safe link",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			mgr, err := app.manager()
			if err != nil {
				return err
			}
			if all {
				res, err := mgr.AdoptAll(discovery.AdoptOptions{
					PreferCopy:  preferCopy,
					AllowRename: allowRename,
				})
				if err != nil {
					return err
				}
				if app.jsonOut {
					return app.writeJSON(res)
				}
				fmt.Fprintf(app.stdout, "Adopted %d skill(s), merged %d duplicate(s), skipped %d.\n", len(res.Adopted), len(res.Merged), len(res.Skipped))
				for _, sv := range res.Adopted {
					fmt.Fprintf(app.stdout, "  + %s <- %s\n", app.style("32;1", sv.ID), sv.OriginalPath)
				}
				for _, mr := range res.Merged {
					fmt.Fprintf(app.stdout, "  = %s <- %s (copy in %s)\n", app.style("32;1", mr.Skill.ID), mr.Path, mr.BackupPath)
				}
				for _, sk := range res.Skipped {
					fmt.Fprintf(app.stdout, "  ! skipped %s: %s\n", sk.Path, sk.Reason)
				}
				return nil
			}
			if len(args) == 0 {
				return &exitError{code: ExitUsage, kind: "usage", err: errors.New("specify a skill path or pass --all")}
			}
			sv, err := mgr.Adopt(args[0], discovery.AdoptOptions{
				SkillID:     customID,
				PreferCopy:  preferCopy,
				AllowRename: allowRename,
			})
			if err != nil {
				return err
			}
			if app.jsonOut {
				return app.writeJSON(sv)
			}
			fmt.Fprintf(app.stdout, "Adopted %s into %s and linked back to %s\n", app.style("32;1", sv.ID), sv.SkillDir, sv.OriginalPath)
			return nil
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "Adopt all discovered unmanaged skills")
	cmd.Flags().StringVar(&customID, "id", "", "Override canonical skill ID")
	cmd.Flags().BoolVar(&preferCopy, "copy", false, "Replace original location using copy mode")
	cmd.Flags().BoolVar(&allowRename, "allow-rename", false, "Auto-suffix skill ID if a collision occurs")
	return cmd
}

func newMergeCmd(app *appContext) *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "merge <path>",
		Short: "Replace a duplicate copy of a managed skill with a link (the copy is moved to backups)",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			mgr, err := app.manager()
			if err != nil {
				return err
			}
			res, err := mgr.Merge(args[0], force)
			if err != nil {
				return err
			}
			if app.jsonOut {
				return app.writeJSON(res)
			}
			fmt.Fprintf(app.stdout, "Merged %s into %s; copy moved to %s\n", res.Path, app.style("32;1", res.Skill.ID), res.BackupPath)
			return nil
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "Merge even if the copy differs from the library version")
	return cmd
}

func newTrackCmd(app *appContext) *cobra.Command {
	var customID string
	var allowRename bool
	cmd := &cobra.Command{
		Use:   "track <path>",
		Short: "Track a skill directory in-place without moving its physical files",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			mgr, err := app.manager()
			if err != nil {
				return err
			}
			sv, err := mgr.Track(args[0], discovery.TrackOptions{
				SkillID:     customID,
				AllowRename: allowRename,
			})
			if err != nil {
				return err
			}
			if app.jsonOut {
				return app.writeJSON(sv)
			}
			fmt.Fprintf(app.stdout, "Tracked %s in-place at %s\n", app.style("36;1", sv.ID), sv.SkillDir)
			return nil
		},
	}
	cmd.Flags().StringVar(&customID, "id", "", "Override skill ID in manifest")
	cmd.Flags().BoolVar(&allowRename, "allow-rename", false, "Auto-suffix skill ID if a collision occurs")
	return cmd
}

func newLinkCmd(app *appContext) *cobra.Command {
	var target, agentID string
	var preferCopy bool
	cmd := &cobra.Command{
		Use:   "link <id>",
		Short: "Project a managed skill to an agent or workspace target",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if strings.TrimSpace(target) == "" {
				return &exitError{code: ExitUsage, kind: "usage", err: errors.New("--target is required")}
			}
			mgr, err := app.manager()
			if err != nil {
				return err
			}
			proj, err := mgr.LinkSkill(core.LinkRequest{
				SkillID:    args[0],
				Target:     target,
				AgentID:    agentID,
				PreferCopy: preferCopy,
			})
			if err != nil {
				return err
			}
			if app.jsonOut {
				return app.writeJSON(proj)
			}
			fmt.Fprintf(app.stdout, "Linked %s -> %s (%s, %s)\n", app.style("32;1", args[0]), proj.TargetPath, proj.Mode, proj.Status)
			return nil
		},
	}
	cmd.Flags().StringVarP(&target, "target", "t", "", "Target agent ID (e.g. claude-code, cursor) or workspace path")
	cmd.Flags().StringVar(&agentID, "agent", "", "Workspace agent directory preset (when --target is a workspace path)")
	cmd.Flags().BoolVar(&preferCopy, "copy", false, "Force copy projection mode")
	_ = cmd.MarkFlagRequired("target")
	return cmd
}

func newUnlinkCmd(app *appContext) *cobra.Command {
	var target, agentID, targetPath string
	cmd := &cobra.Command{
		Use:   "unlink <id>",
		Short: "Safely remove a skill projection from an agent or workspace",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if strings.TrimSpace(target) == "" && strings.TrimSpace(targetPath) == "" {
				return &exitError{code: ExitUsage, kind: "usage", err: errors.New("specify --target or --path")}
			}
			mgr, err := app.manager()
			if err != nil {
				return err
			}
			if err := mgr.UnlinkSkill(core.UnlinkRequest{
				SkillID:    args[0],
				Target:     target,
				AgentID:    agentID,
				TargetPath: targetPath,
			}); err != nil {
				return err
			}
			if app.jsonOut {
				return app.writeJSON(map[string]any{
					"skill_id": args[0],
					"target":   target,
					"unlinked": true,
				})
			}
			fmt.Fprintf(app.stdout, "Unlinked %s from %s\n", args[0], firstNonEmpty(target, targetPath))
			return nil
		},
	}
	cmd.Flags().StringVarP(&target, "target", "t", "", "Target agent ID or workspace path")
	cmd.Flags().StringVar(&agentID, "agent", "", "Workspace agent adapter preset")
	cmd.Flags().StringVar(&targetPath, "path", "", "Exact projection target path to unlink")
	return cmd
}

func newRemoveCmd(app *appContext) *cobra.Command {
	return &cobra.Command{
		Use:     "remove <id>",
		Aliases: []string{"rm", "uninstall"},
		Short:   "Unlink and remove a skill from SkillDeck (preserves local-tracked source files)",
		Args:    cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			mgr, err := app.manager()
			if err != nil {
				return err
			}
			if err := mgr.RemoveSkill(args[0]); err != nil {
				return err
			}
			if app.jsonOut {
				return app.writeJSON(map[string]any{
					"skill_id": args[0],
					"removed":  true,
				})
			}
			fmt.Fprintf(app.stdout, "Removed skill %s\n", args[0])
			return nil
		},
	}
}

func newUpdateCmd(app *appContext) *cobra.Command {
	return &cobra.Command{
		Use:   "update <id>",
		Short: "Pull latest upstream changes for a git-sourced skill",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			mgr, err := app.manager()
			if err != nil {
				return err
			}
			sv, err := mgr.UpdateSkill(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if app.jsonOut {
				return app.writeJSON(sv)
			}
			fmt.Fprintf(app.stdout, "Updated %s (%s)\n", app.style("32;1", sv.ID), sv.ContentHash)
			return nil
		},
	}
}

func newScanCmd(app *appContext) *cobra.Command {
	return &cobra.Command{
		Use:   "scan",
		Short: "Scan global agent folders and workspaces for scattered unmanaged skills",
		RunE: func(_ *cobra.Command, _ []string) error {
			mgr, err := app.manager()
			if err != nil {
				return err
			}
			res, err := mgr.Scan()
			if err != nil {
				return err
			}
			if app.jsonOut {
				return app.writeJSON(res)
			}
			if len(res.Unmanaged) == 0 {
				fmt.Fprintln(app.stdout, "All discovered skills are managed.")
				return nil
			}
			tw := tabwriter.NewWriter(app.stdout, 0, 2, 2, ' ', 0)
			fmt.Fprintln(tw, "NAME\tSCOPE\tAGENT\tPATH")
			for _, u := range res.Unmanaged {
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", u.Name, u.Scope, firstNonEmpty(u.AgentID, "-"), u.Path)
			}
			_ = tw.Flush()
			return nil
		},
	}
}

func newDoctorCmd(app *appContext) *cobra.Command {
	var fix bool
	var issueID string
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check links, drift, collisions, and frontmatter; optionally auto-repair safely",
		RunE: func(_ *cobra.Command, _ []string) error {
			mgr, err := app.manager()
			if err != nil {
				return err
			}
			var report *doctor.Report
			if fix {
				report, err = mgr.DoctorFix(issueID)
			} else {
				report, err = mgr.DoctorCheck()
			}
			if err != nil {
				return err
			}
			if app.jsonOut {
				if err := app.writeJSON(report); err != nil {
					return err
				}
			} else {
				if len(report.Issues) == 0 {
					fmt.Fprintf(app.stdout, "%s All %d skill(s) and projections are healthy.\n", app.style("32;1", "OK"), report.SkillCount)
				} else {
					for _, iss := range report.Issues {
						statusTag := string(iss.Severity)
						if iss.Fixed {
							statusTag = "fixed"
						}
						fmt.Fprintf(app.stdout, "[%s] %s — %s\n", statusTag, iss.Kind, iss.Message)
						if iss.Remediation != "" && !iss.Fixed {
							fmt.Fprintf(app.stdout, "       fix: %s\n", iss.Remediation)
						}
					}
					fmt.Fprintf(app.stdout, "\nSummary: %d error(s), %d warning(s), %d info, %d fixed\n",
						report.ErrorCount, report.WarningCount, report.InfoCount, report.FixedCount)
				}
			}
			if report.ErrorCount > 0 {
				return &exitError{
					code: ExitUnhealthy,
					kind: "unhealthy",
					err:  fmt.Errorf("doctor reported %d error(s)", report.ErrorCount),
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&fix, "fix", false, "Safely auto-repair fixable broken links, copy drift, and stale hashes")
	cmd.Flags().StringVar(&issueID, "issue", "", "Repair only a specific issue ID (requires --fix)")
	return cmd
}

func newScaffoldCmd(app *appContext) *cobra.Command {
	var desc, license, author, outputDir string
	var tags, targets []string
	cmd := &cobra.Command{
		Use:   "scaffold <name>",
		Short: "Create a new validated SKILL.md skill template",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			mgr, err := app.manager()
			if err != nil {
				return err
			}
			sv, err := mgr.ScaffoldSkill(core.ScaffoldRequest{
				Name:        args[0],
				Description: desc,
				License:     license,
				Author:      author,
				Tags:        tags,
				Targets:     targets,
				OutputDir:   outputDir,
			})
			if err != nil {
				return err
			}
			if app.jsonOut {
				return app.writeJSON(sv)
			}
			fmt.Fprintf(app.stdout, "Scaffolded %s at %s\n", app.style("32;1", sv.ID), sv.SkillDir)
			return nil
		},
	}
	cmd.Flags().StringVarP(&desc, "description", "d", "", "Skill description")
	cmd.Flags().StringVar(&license, "license", "MIT", "License identifier")
	cmd.Flags().StringVar(&author, "author", "", "Author name")
	cmd.Flags().StringSliceVar(&tags, "tag", nil, "Tags for searchability")
	cmd.Flags().StringSliceVarP(&targets, "target", "t", nil, "Target agent IDs or workspace paths to link immediately")
	cmd.Flags().StringVar(&outputDir, "output", "", "Create under this directory and track in-place instead of canonical store")
	return cmd
}

func newInitCmd(app *appContext) *cobra.Command {
	var targets []string
	var force bool
	cmd := &cobra.Command{
		Use:     "init",
		Aliases: []string{"install-self"},
		Short:   "Install the embedded skill-manager meta-skill into SkillDeck and detected agents",
		RunE: func(_ *cobra.Command, _ []string) error {
			mgr, err := app.manager()
			if err != nil {
				return err
			}
			res, err := metaskill.Install(mgr, targets, force)
			if err != nil {
				return err
			}
			if app.jsonOut {
				return app.writeJSON(res)
			}
			fmt.Fprintf(app.stdout, "Installed meta-skill %s at %s\n", app.style("32;1", res.Skill.ID), res.Skill.SkillDir)
			if len(res.LinkedTargets) > 0 {
				fmt.Fprintf(app.stdout, "Linked to agents: %s\n", strings.Join(res.LinkedTargets, ", "))
			} else {
				fmt.Fprintln(app.stdout, "No installed agents auto-detected; link explicitly with `sd link skill-manager --target <agent>`.")
			}
			return nil
		},
	}
	cmd.Flags().StringSliceVarP(&targets, "target", "t", nil, "Specific agent IDs or workspaces to link the meta-skill to")
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite existing skill-manager SKILL.md with latest embedded version")
	return cmd
}

func newAgentsCmd(app *appContext) *cobra.Command {
	return &cobra.Command{
		Use:   "agents",
		Short: "List supported and detected agent adapters",
		RunE: func(_ *cobra.Command, _ []string) error {
			mgr, err := app.manager()
			if err != nil {
				return err
			}
			agents, err := mgr.ListAgents()
			if err != nil {
				return err
			}
			if app.jsonOut {
				return app.writeJSON(map[string]any{"agents": agents})
			}
			tw := tabwriter.NewWriter(app.stdout, 0, 2, 2, ' ', 0)
			fmt.Fprintln(tw, "ID\tNAME\tINSTALLED\tACTIVE\tGLOBAL DIR")
			for _, a := range agents {
				inst := "no"
				if a.Installed {
					inst = "yes"
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%s\n", a.ID, a.DisplayName, inst, a.ActiveSkillCount, a.PrimaryGlobalDir)
			}
			_ = tw.Flush()
			return nil
		},
	}
}

func newWorkspaceCmd(app *appContext) *cobra.Command {
	wsCmd := &cobra.Command{
		Use:   "workspace",
		Short: "Manage registered project workspaces",
	}

	wsCmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List registered workspaces",
		RunE: func(_ *cobra.Command, _ []string) error {
			mgr, err := app.manager()
			if err != nil {
				return err
			}
			list, err := mgr.ListWorkspaces()
			if err != nil {
				return err
			}
			if app.jsonOut {
				return app.writeJSON(map[string]any{"workspaces": list})
			}
			if len(list) == 0 {
				fmt.Fprintln(app.stdout, "No registered workspaces. Run `sd workspace add <path>`.")
				return nil
			}
			tw := tabwriter.NewWriter(app.stdout, 0, 2, 2, ' ', 0)
			fmt.Fprintln(tw, "NAME\tACTIVE\tPATH")
			for _, ws := range list {
				fmt.Fprintf(tw, "%s\t%d\t%s\n", ws.Name, ws.ActiveSkillCount, ws.Path)
			}
			_ = tw.Flush()
			return nil
		},
	})

	var wsName string
	addWS := &cobra.Command{
		Use:   "add <path>",
		Short: "Register a project workspace root for scanning and projections",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			mgr, err := app.manager()
			if err != nil {
				return err
			}
			rec, err := mgr.AddWorkspace(args[0], wsName)
			if err != nil {
				return err
			}
			if app.jsonOut {
				return app.writeJSON(rec)
			}
			fmt.Fprintf(app.stdout, "Registered workspace %s (%s)\n", rec.Name, rec.Path)
			return nil
		},
	}
	addWS.Flags().StringVar(&wsName, "name", "", "Optional display name for workspace")
	wsCmd.AddCommand(addWS)

	wsCmd.AddCommand(&cobra.Command{
		Use:     "remove <path>",
		Aliases: []string{"rm"},
		Short:   "Unregister a project workspace root",
		Args:    cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			mgr, err := app.manager()
			if err != nil {
				return err
			}
			if err := mgr.RemoveWorkspace(args[0]); err != nil {
				return err
			}
			if app.jsonOut {
				return app.writeJSON(map[string]any{"removed": true, "path": args[0]})
			}
			fmt.Fprintf(app.stdout, "Unregistered workspace %s\n", args[0])
			return nil
		},
	})

	return wsCmd
}

func newMCPCmd(app *appContext) *cobra.Command {
	return &cobra.Command{
		Use:   "mcp",
		Short: "Start the SkillDeck MCP server over stdio",
		RunE: func(_ *cobra.Command, _ []string) error {
			mgr, err := app.manager()
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return mcpserver.RunStdio(ctx, mgr)
		},
	}
}

func newUICmd(app *appContext) *cobra.Command {
	var webMode bool
	var addr string
	cmd := &cobra.Command{
		Use:   "ui",
		Short: "Launch the SkillDeck Desktop GUI (or local web server mode)",
		RunE: func(_ *cobra.Command, _ []string) error {
			binPath := findDesktopBinary()
			if binPath == "" {
				return errors.New("SkillDeck desktop binary (`skilldeck-desktop`) not found in PATH or beside `sd`; build it with `go build -o bin/skilldeck-desktop ./cmd/desktop`")
			}
			var launchArgs []string
			if webMode {
				launchArgs = append(launchArgs, "--web", "--addr", addr)
			}
			c := exec.Command(binPath, launchArgs...)
			c.Stdout = app.stdout
			c.Stderr = app.stderr
			if app.homeDir != "" {
				c.Env = append(os.Environ(), store.EnvHome+"="+app.homeDir)
			}
			return c.Run()
		},
	}
	cmd.Flags().BoolVar(&webMode, "web", false, "Run desktop app in local HTTP web server mode")
	cmd.Flags().StringVar(&addr, "addr", "127.0.0.1:47321", "Listen address for --web mode")
	return cmd
}

func newVersionCmd(app *appContext) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print SkillDeck CLI version",
		RunE: func(_ *cobra.Command, _ []string) error {
			if app.jsonOut {
				return app.writeJSON(map[string]any{"version": Version})
			}
			fmt.Fprintf(app.stdout, "sd (SkillDeck) %s\n", Version)
			return nil
		},
	}
}

func renderSkillTable(app *appContext, skills []core.SkillView) {
	tw := tabwriter.NewWriter(app.stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tSOURCE\tAGENTS\tHEALTH\tDESCRIPTION")
	for _, s := range skills {
		agents := make([]string, 0, len(s.Projections))
		for _, p := range s.Projections {
			if p.TargetType == store.TargetTypeAgent {
				agents = append(agents, p.TargetID)
			} else {
				agents = append(agents, "ws:"+filepath.Base(p.TargetID))
			}
		}
		agentStr := "-"
		if len(agents) > 0 {
			agentStr = strings.Join(agents, ",")
		}
		health := "ok"
		if !s.Healthy {
			health = fmt.Sprintf("%dE/%dW", s.ErrorCount, s.WarningCount)
		}
		desc := s.Description
		if len(desc) > 54 {
			desc = desc[:51] + "..."
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", s.ID, s.SourceType, agentStr, health, desc)
	}
	_ = tw.Flush()
}

func findDesktopBinary() string {
	candidates := []string{"skilldeck-desktop", "skillx-desktop", "SkillDeck"}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		for _, name := range candidates {
			p := filepath.Join(dir, name)
			if info, err := os.Stat(p); err == nil && !info.IsDir() {
				return p
			}
		}
	}
	for _, name := range candidates {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}
