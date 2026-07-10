package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/mavry/mavry/daemon/internal/bootstrap"
	"github.com/mavry/mavry/daemon/internal/client"
	"github.com/mavry/mavry/daemon/internal/store/sqlite"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(2)
	}

	switch os.Args[1] {
	case "store":
		runStore(os.Args[2:])
		return
	}

	info := readListenerInfo()

	switch os.Args[1] {
	case "health":
		runHealth(info)
	case "workspace":
		runWorkspace(info, os.Args[2:])
	case "files":
		runFiles(info, os.Args[2:])
	case "terminal":
		runTerminal(info, os.Args[2:])
	case "task":
		runTask(info, os.Args[2:])
	case "app":
		runApp(info, os.Args[2:])
	case "app-factory":
		runAppFactory(info, os.Args[2:])
	case "git-patch":
		runGitPatch(info, os.Args[2:])
	case "agent":
		runAgent(info, os.Args[2:])
	default:
		printUsage()
		os.Exit(2)
	}
}

func commandNeedsListenerInfo(command string) bool {
	return command != "store"
}

func readListenerInfo() bootstrap.ListenerInfo {
	path := os.Getenv("MAVRY_LISTENER_INFO")
	if path == "" {
		fmt.Fprintln(os.Stderr, "MAVRY_LISTENER_INFO is required")
		os.Exit(2)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}

	var info bootstrap.ListenerInfo
	if err := json.Unmarshal(content, &info); err != nil {
		log.Fatal(err)
	}

	return info
}

func runHealth(info bootstrap.ListenerInfo) {
	health, err := client.GetHealth(info.Endpoint, info.Token)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("%s %s\n", health.Service, health.Status)
}

func runWorkspace(info bootstrap.ListenerInfo, args []string) {
	if len(args) == 1 && args[0] == "list" {
		workspaces, err := client.ListWorkspaces(info.Endpoint, info.Token)
		if err != nil {
			log.Fatal(err)
		}
		for _, workspace := range workspaces {
			fmt.Printf("%s\t%s\t%s\n", workspace.ID, workspace.Name, workspace.Root)
		}
		return
	}

	if len(args) == 3 && args[0] == "create" {
		workspace, err := client.CreateWorkspace(info.Endpoint, info.Token, client.CreateWorkspaceInput{
			Name: args[1],
			Root: args[2],
		})
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%s\t%s\t%s\n", workspace.ID, workspace.Name, workspace.Root)
		return
	}

	if len(args) == 2 && args[0] == "workbench" {
		snapshot, err := client.GetWorkbenchSnapshot(info.Endpoint, info.Token, args[1])
		if err != nil {
			log.Fatal(err)
		}
		printWorkbenchSnapshot(snapshot)
		return
	}

	if len(args) >= 5 && args[0] == "open-node" {
		workspaceID := args[1]
		node := client.WorkbenchNode{Kind: args[2], ID: workbenchNodeID(args[2], args[3]), Title: strings.Join(args[4:], " ")}
		saved, err := openWorkbenchNode(info, workspaceID, node)
		if err != nil {
			log.Fatal(err)
		}
		printWorkbenchSnapshot(saved)
		return
	}

	if len(args) >= 5 && args[0] == "open-app" {
		workspaceID := args[1]
		node := client.WorkbenchNode{
			Kind:  "app",
			ID:    workbenchNodeID("app", args[2]),
			Title: strings.Join(args[4:], " "),
			State: map[string]string{"runtimeUrl": args[3]},
		}
		saved, err := openWorkbenchNode(info, workspaceID, node)
		if err != nil {
			log.Fatal(err)
		}
		printWorkbenchSnapshot(saved)
		return
	}

	if len(args) == 3 && args[0] == "close-node" {
		workspaceID := args[1]
		nodeID := args[2]
		snapshot, err := client.GetWorkbenchSnapshot(info.Endpoint, info.Token, workspaceID)
		if err != nil {
			log.Fatal(err)
		}
		snapshot.Version++
		snapshot.Nodes = removeWorkbenchNode(snapshot.Nodes, nodeID)
		if snapshot.ActiveNode == nodeID {
			snapshot.ActiveNode = ""
			if len(snapshot.Nodes) > 0 {
				snapshot.ActiveNode = snapshot.Nodes[0].ID
			}
		}
		saved, err := client.SaveWorkbenchSnapshot(info.Endpoint, info.Token, workspaceID, snapshot)
		if err != nil {
			log.Fatal(err)
		}
		printWorkbenchSnapshot(saved)
		return
	}

	if len(args) == 4 && args[0] == "move-node" {
		workspaceID := args[1]
		targetIndex, err := strconv.Atoi(args[3])
		if err != nil {
			log.Fatal(err)
		}
		snapshot, err := client.GetWorkbenchSnapshot(info.Endpoint, info.Token, workspaceID)
		if err != nil {
			log.Fatal(err)
		}
		snapshot.Version++
		snapshot.Nodes = moveWorkbenchNode(snapshot.Nodes, args[2], targetIndex)
		saved, err := client.SaveWorkbenchSnapshot(info.Endpoint, info.Token, workspaceID, snapshot)
		if err != nil {
			log.Fatal(err)
		}
		printWorkbenchSnapshot(saved)
		return
	}

	printUsage()
	os.Exit(2)
}

func runFiles(info bootstrap.ListenerInfo, args []string) {
	if len(args) == 3 && args[0] == "list" {
		entries, err := client.ListFiles(info.Endpoint, info.Token, args[1], args[2])
		if err != nil {
			log.Fatal(err)
		}
		for _, entry := range entries {
			fmt.Printf("%s\t%s\t%d\n", entry.Kind, entry.Path, entry.Bytes)
		}
		return
	}

	if len(args) == 3 && args[0] == "preview" {
		preview, err := client.PreviewFile(info.Endpoint, info.Token, args[1], args[2])
		if err != nil {
			log.Fatal(err)
		}
		fmt.Print(preview.Content)
		return
	}

	if len(args) == 3 && args[0] == "search" {
		results, err := client.SearchFiles(info.Endpoint, info.Token, args[1], args[2])
		if err != nil {
			log.Fatal(err)
		}
		for _, result := range results {
			fmt.Printf("%s\t%d\n", result.Path, result.Score)
		}
		return
	}
	if len(args) >= 4 && args[0] == "write" {
		entry, err := client.WriteFile(info.Endpoint, info.Token, args[1], args[2], strings.Join(args[3:], " "))
		if err != nil {
			log.Fatal(err)
		}
		printFileEntry(entry)
		return
	}
	if len(args) == 3 && args[0] == "mkdir" {
		entry, err := client.CreateDirectory(info.Endpoint, info.Token, args[1], args[2])
		if err != nil {
			log.Fatal(err)
		}
		printFileEntry(entry)
		return
	}
	if len(args) == 4 && args[0] == "copy" {
		entry, err := client.CopyFile(info.Endpoint, info.Token, args[1], args[2], args[3])
		if err != nil {
			log.Fatal(err)
		}
		printFileEntry(entry)
		return
	}
	if len(args) == 4 && args[0] == "move" {
		entry, err := client.MoveFile(info.Endpoint, info.Token, args[1], args[2], args[3])
		if err != nil {
			log.Fatal(err)
		}
		printFileEntry(entry)
		return
	}
	if len(args) == 3 && args[0] == "delete" {
		entry, err := client.DeleteFile(info.Endpoint, info.Token, args[1], args[2])
		if err != nil {
			log.Fatal(err)
		}
		printFileEntry(entry)
		return
	}

	printUsage()
	os.Exit(2)
}

func runTerminal(info bootstrap.ListenerInfo, args []string) {
	if len(args) == 2 && args[0] == "create" {
		session, err := client.CreateTerminal(info.Endpoint, info.Token, args[1], client.CreateTerminalInput{})
		if err != nil {
			log.Fatal(err)
		}
		printTerminal(session)
		return
	}
	if len(args) == 2 && args[0] == "snapshot" {
		session, err := client.GetTerminal(info.Endpoint, info.Token, args[1])
		if err != nil {
			log.Fatal(err)
		}
		printTerminal(session)
		return
	}
	if len(args) >= 3 && args[0] == "input" {
		entry, err := client.SendTerminalInput(info.Endpoint, info.Token, args[1], strings.Join(args[2:], " "))
		if err != nil {
			log.Fatal(err)
		}
		printTerminalEntry(entry)
		return
	}
	if len(args) >= 3 && args[0] == "output" {
		entry, err := client.AppendTerminalOutput(info.Endpoint, info.Token, args[1], strings.Join(args[2:], " "))
		if err != nil {
			log.Fatal(err)
		}
		printTerminalEntry(entry)
		return
	}
	if len(args) == 4 && args[0] == "resize" {
		columns, err := strconv.Atoi(args[2])
		if err != nil {
			log.Fatal(err)
		}
		rows, err := strconv.Atoi(args[3])
		if err != nil {
			log.Fatal(err)
		}
		session, err := client.ResizeTerminal(info.Endpoint, info.Token, args[1], columns, rows)
		if err != nil {
			log.Fatal(err)
		}
		printTerminal(session)
		return
	}
	if len(args) == 2 && args[0] == "close" {
		session, err := client.CloseTerminal(info.Endpoint, info.Token, args[1])
		if err != nil {
			log.Fatal(err)
		}
		printTerminal(session)
		return
	}

	printUsage()
	os.Exit(2)
}

func runTask(info bootstrap.ListenerInfo, args []string) {
	if len(args) >= 3 && args[0] == "create" {
		task, err := client.CreateTask(info.Endpoint, info.Token, args[1], client.CreateTaskInput{
			Title: args[2],
			Body:  strings.Join(args[3:], " "),
		})
		if err != nil {
			log.Fatal(err)
		}
		printTask(task)
		return
	}
	if len(args) == 2 && args[0] == "list" {
		tasks, err := client.ListTasks(info.Endpoint, info.Token, args[1])
		if err != nil {
			log.Fatal(err)
		}
		for _, task := range tasks {
			printTask(task)
		}
		return
	}
	if len(args) >= 3 && args[0] == "status" {
		input := client.UpdateTaskStatusInput{Status: args[2]}
		if len(args) >= 4 {
			input.AgentSessionID = args[3]
		}
		task, err := client.UpdateTaskStatus(info.Endpoint, info.Token, args[1], input)
		if err != nil {
			log.Fatal(err)
		}
		printTask(task)
		return
	}
	if len(args) >= 3 && args[0] == "run" {
		run, err := client.StartTaskRun(info.Endpoint, info.Token, args[1], client.StartTaskRunInput{
			AgentSessionID: args[2],
			Summary:        strings.Join(args[3:], " "),
		})
		if err != nil {
			log.Fatal(err)
		}
		printTaskRun(run)
		printAgentWorkStarted(run.AgentSessionID, "task-run", run.ID, 0)
		return
	}
	if len(args) == 2 && args[0] == "runs" {
		runs, err := client.ListTaskRuns(info.Endpoint, info.Token, args[1])
		if err != nil {
			log.Fatal(err)
		}
		for _, run := range runs {
			printTaskRun(run)
		}
		return
	}
	if len(args) >= 4 && args[0] == "log" {
		logEntry, err := client.AppendTaskRunLog(info.Endpoint, info.Token, args[1], client.AppendTaskRunLogInput{
			Level:   args[2],
			Message: strings.Join(args[3:], " "),
		})
		if err != nil {
			log.Fatal(err)
		}
		printTaskRunLog(logEntry)
		return
	}
	if len(args) == 2 && args[0] == "logs" {
		logs, err := client.ListTaskRunLogs(info.Endpoint, info.Token, args[1])
		if err != nil {
			log.Fatal(err)
		}
		for _, logEntry := range logs {
			printTaskRunLog(logEntry)
		}
		return
	}
	if len(args) == 3 && args[0] == "complete" {
		run, err := client.CompleteTaskRun(info.Endpoint, info.Token, args[1], client.CompleteTaskRunInput{Status: args[2]})
		if err != nil {
			log.Fatal(err)
		}
		printTaskRun(run)
		return
	}

	printUsage()
	os.Exit(2)
}

func runApp(info bootstrap.ListenerInfo, args []string) {
	if len(args) == 3 && args[0] == "install" {
		installation, err := client.InstallApp(info.Endpoint, info.Token, args[1], client.InstallAppInput{PackageDir: args[2]})
		if err != nil {
			log.Fatal(err)
		}
		printAppInstallation(installation)
		return
	}
	if len(args) == 2 && args[0] == "list" {
		installations, err := client.ListApps(info.Endpoint, info.Token, args[1])
		if err != nil {
			log.Fatal(err)
		}
		for _, installation := range installations {
			printAppInstallation(installation)
		}
		return
	}
	if len(args) == 2 && args[0] == "start" {
		installation, err := client.StartApp(info.Endpoint, info.Token, args[1])
		if err != nil {
			log.Fatal(err)
		}
		printAppInstallation(installation)
		return
	}
	if len(args) == 2 && args[0] == "stop" {
		installation, err := client.StopApp(info.Endpoint, info.Token, args[1])
		if err != nil {
			log.Fatal(err)
		}
		printAppInstallation(installation)
		return
	}
	if len(args) == 2 && args[0] == "restart" {
		installation, err := client.RestartApp(info.Endpoint, info.Token, args[1])
		if err != nil {
			log.Fatal(err)
		}
		printAppInstallation(installation)
		return
	}
	if len(args) == 2 && args[0] == "logs" {
		logs, err := client.GetAppLogs(info.Endpoint, info.Token, args[1])
		if err != nil {
			log.Fatal(err)
		}
		printAppLogs(logs)
		return
	}
	if len(args) == 2 && args[0] == "uninstall" {
		installation, err := client.UninstallApp(info.Endpoint, info.Token, args[1])
		if err != nil {
			log.Fatal(err)
		}
		printAppInstallation(installation)
		return
	}

	printUsage()
	os.Exit(2)
}

func runAppFactory(info bootstrap.ListenerInfo, args []string) {
	if len(args) >= 3 && args[0] == "create" {
		input := parseAppFactoryCreateArgs(args[2:])
		if input.Prompt == "" {
			printUsage()
			os.Exit(2)
		}
		job, err := client.CreateAppFactoryJob(info.Endpoint, info.Token, args[1], client.CreateAppFactoryJobInput{
			Prompt:   input.Prompt,
			Provider: input.Provider,
			Target:   input.Target,
		})
		if err != nil {
			log.Fatal(err)
		}
		printAppFactoryJob(job)
		printAgentWorkStarted(job.AgentSessionID, "app-factory-job", job.ID, 0)
		return
	}
	if len(args) == 2 && args[0] == "list" {
		jobs, err := client.ListAppFactoryJobs(info.Endpoint, info.Token, args[1])
		if err != nil {
			log.Fatal(err)
		}
		for _, job := range jobs {
			printAppFactoryJob(job)
		}
		return
	}
	if len(args) == 2 && args[0] == "validate" {
		job, err := client.ValidateAppFactoryJob(info.Endpoint, info.Token, args[1])
		if err != nil {
			log.Fatal(err)
		}
		printAppFactoryJob(job)
		printAgentWorkStarted(job.AgentSessionID, "app-factory-job", job.ID, 0)
		return
	}
	if len(args) == 2 && args[0] == "publish" {
		result, err := client.PublishAppFactoryJob(info.Endpoint, info.Token, args[1])
		if err != nil {
			log.Fatal(err)
		}
		printAppFactoryJob(result.Job)
		printAppInstallation(result.Installation)
		return
	}
	if len(args) == 2 && args[0] == "rollback" {
		result, err := client.RollbackAppFactoryJob(info.Endpoint, info.Token, args[1])
		if err != nil {
			log.Fatal(err)
		}
		printAppFactoryJob(result.Job)
		printAppInstallation(result.Installation)
		return
	}
	if len(args) == 2 && args[0] == "repair" {
		job, err := client.RepairAppFactoryJob(info.Endpoint, info.Token, args[1])
		if err != nil {
			log.Fatal(err)
		}
		printAppFactoryJob(job)
		return
	}
	if len(args) == 2 && args[0] == "logs" {
		logs, err := client.ListAppFactoryJobLogs(info.Endpoint, info.Token, args[1])
		if err != nil {
			log.Fatal(err)
		}
		for _, logEntry := range logs {
			printAppFactoryJobLog(logEntry)
		}
		return
	}

	printUsage()
	os.Exit(2)
}

func parseAppFactoryCreateArgs(args []string) client.CreateAppFactoryJobInput {
	input := client.CreateAppFactoryJobInput{}
	promptParts := make([]string, 0, len(args))
	for index := 0; index < len(args); index++ {
		switch args[index] {
		case "--provider":
			if index+1 >= len(args) {
				return client.CreateAppFactoryJobInput{}
			}
			input.Provider = args[index+1]
			index++
		case "--target":
			if index+1 >= len(args) {
				return client.CreateAppFactoryJobInput{}
			}
			input.Target = args[index+1]
			index++
		default:
			promptParts = append(promptParts, args[index])
		}
	}
	input.Prompt = strings.Join(promptParts, " ")
	return input
}

func runGitPatch(info bootstrap.ListenerInfo, args []string) {
	if len(args) == 3 && (args[0] == "apply" || args[0] == "revert") {
		content, err := os.ReadFile(args[2])
		if err != nil {
			log.Fatal(err)
		}
		input := client.GitPatchInput{Root: args[1], Patch: string(content)}
		var result client.GitPatchResult
		if args[0] == "apply" {
			result, err = client.ApplyGitPatch(info.Endpoint, info.Token, input)
		} else {
			result, err = client.RevertGitPatch(info.Endpoint, info.Token, input)
		}
		if err != nil {
			log.Fatal(err)
		}
		printGitPatchResult(result)
		return
	}

	printUsage()
	os.Exit(2)
}

func runStore(args []string) {
	if len(args) == 1 && args[0] == "migrations" {
		fmt.Print(formatStoreMigrations())
		return
	}

	printUsage()
	os.Exit(2)
}

func formatStoreMigrations() string {
	var builder strings.Builder
	for _, migration := range sqlite.Migrations() {
		fmt.Fprintf(&builder, "-- %d %s\n%s\n", migration.Version, migration.Name, strings.TrimSpace(migration.SQL))
	}
	return builder.String()
}

func runAgent(info bootstrap.ListenerInfo, args []string) {
	if len(args) == 1 && args[0] == "targets" {
		targets, err := client.ListAgentTargets(info.Endpoint, info.Token)
		if err != nil {
			log.Fatal(err)
		}
		for _, target := range targets {
			printAgentTarget(target)
		}
		return
	}
	if len(args) == 4 && args[0] == "create" {
		session, err := client.CreateAgentSession(info.Endpoint, info.Token, args[1], client.CreateAgentSessionInput{Provider: args[2], Target: args[3]})
		if err != nil {
			log.Fatal(err)
		}
		printAgentSession(session)
		return
	}
	if len(args) == 2 && args[0] == "list" {
		sessions, err := client.ListAgentSessions(info.Endpoint, info.Token, args[1])
		if err != nil {
			log.Fatal(err)
		}
		for _, session := range sessions {
			printAgentSession(session)
		}
		return
	}
	if len(args) >= 3 && args[0] == "send" {
		messages, err := client.SendAgentInput(info.Endpoint, info.Token, args[1], strings.Join(args[2:], " "))
		if err != nil {
			log.Fatal(err)
		}
		for _, message := range messages {
			printAgentMessage(message)
		}
		printAgentWorkStarted(args[1], "agent-session", args[1], lastAgentMessageVersion(messages))
		return
	}
	if len(args) == 3 && args[0] == "messages" {
		afterVersion, err := strconv.ParseInt(args[2], 10, 64)
		if err != nil {
			log.Fatal(err)
		}
		messages, err := client.ListAgentMessages(info.Endpoint, info.Token, args[1], afterVersion)
		if err != nil {
			log.Fatal(err)
		}
		for _, message := range messages {
			printAgentMessage(message)
		}
		return
	}
	if len(args) == 2 && args[0] == "cancel" {
		session, err := client.CancelAgentSession(info.Endpoint, info.Token, args[1])
		if err != nil {
			log.Fatal(err)
		}
		printAgentSession(session)
		return
	}
	if len(args) == 2 && args[0] == "resume" {
		session, err := client.ResumeAgentSession(info.Endpoint, info.Token, args[1])
		if err != nil {
			log.Fatal(err)
		}
		printAgentSession(session)
		return
	}
	if len(args) == 2 && args[0] == "pin" {
		printManagedAgentSession(client.PinAgentSession(info.Endpoint, info.Token, args[1]))
		return
	}
	if len(args) == 2 && args[0] == "unpin" {
		printManagedAgentSession(client.UnpinAgentSession(info.Endpoint, info.Token, args[1]))
		return
	}
	if len(args) == 2 && args[0] == "hide" {
		printManagedAgentSession(client.HideAgentSession(info.Endpoint, info.Token, args[1]))
		return
	}
	if len(args) == 2 && args[0] == "delete" {
		printManagedAgentSession(client.DeleteAgentSession(info.Endpoint, info.Token, args[1]))
		return
	}
	if len(args) >= 5 && args[0] == "tool-call" {
		call, err := client.RecordAgentToolCall(info.Endpoint, info.Token, args[1], client.RecordAgentToolCallInput{
			MessageID: args[2],
			Name:      args[3],
			Status:    args[4],
			Summary:   strings.Join(args[5:], " "),
		})
		if err != nil {
			log.Fatal(err)
		}
		printAgentToolCall(call)
		return
	}
	if len(args) >= 5 && args[0] == "generated-file" {
		file, err := client.RecordAgentGeneratedFile(info.Endpoint, info.Token, args[1], client.RecordAgentGeneratedFileInput{
			MessageID: args[2],
			Path:      args[3],
			Change:    args[4],
			Summary:   strings.Join(args[5:], " "),
		})
		if err != nil {
			log.Fatal(err)
		}
		printAgentGeneratedFile(file)
		return
	}
	if len(args) == 4 && args[0] == "approval" {
		approval, err := client.CreateAgentApproval(info.Endpoint, info.Token, args[1], client.CreateAgentApprovalInput{Kind: args[2], Summary: args[3]})
		if err != nil {
			log.Fatal(err)
		}
		printAgentApproval(approval)
		return
	}
	if len(args) == 3 && args[0] == "resolve-approval" {
		approval, err := client.ResolveAgentApproval(info.Endpoint, info.Token, args[1], client.ResolveAgentApprovalInput{Status: args[2]})
		if err != nil {
			log.Fatal(err)
		}
		printAgentApproval(approval)
		return
	}
	if len(args) >= 3 && args[0] == "ask" {
		prompt, err := client.CreateAgentInteractive(info.Endpoint, info.Token, args[1], client.CreateAgentInteractiveInput{Question: strings.Join(args[2:], " ")})
		if err != nil {
			log.Fatal(err)
		}
		printAgentInteractive(prompt)
		return
	}
	if len(args) >= 3 && args[0] == "answer" {
		prompt, err := client.AnswerAgentInteractive(info.Endpoint, info.Token, args[1], strings.Join(args[2:], " "))
		if err != nil {
			log.Fatal(err)
		}
		printAgentInteractive(prompt)
		return
	}
	if len(args) == 2 && args[0] == "requests" {
		pending, err := client.ListAgentRequests(info.Endpoint, info.Token, args[1])
		if err != nil {
			log.Fatal(err)
		}
		for _, approval := range pending.Approvals {
			printAgentApproval(approval)
		}
		for _, prompt := range pending.Interactive {
			printAgentInteractive(prompt)
		}
		return
	}

	printUsage()
	os.Exit(2)
}

func printWorkbenchSnapshot(snapshot client.WorkbenchSnapshot) {
	fmt.Printf("%s\t%d\t%s\n", snapshot.WorkspaceID, snapshot.Version, snapshot.ActiveNode)
	for _, node := range snapshot.Nodes {
		fmt.Printf("%s\t%s\t%s\n", node.ID, node.Kind, node.Title)
	}
}

func openWorkbenchNode(info bootstrap.ListenerInfo, workspaceID string, node client.WorkbenchNode) (client.WorkbenchSnapshot, error) {
	snapshot, err := client.GetWorkbenchSnapshot(info.Endpoint, info.Token, workspaceID)
	if err != nil {
		return client.WorkbenchSnapshot{}, err
	}
	snapshot.Version++
	snapshot.ActiveNode = node.ID
	snapshot.Nodes = upsertWorkbenchNode(snapshot.Nodes, node)
	return client.SaveWorkbenchSnapshot(info.Endpoint, info.Token, workspaceID, snapshot)
}

func workbenchNodeID(kind string, rawID string) string {
	if kind == "files" {
		return "node_files"
	}
	return kind + ":" + url.PathEscape(rawID)
}

func upsertWorkbenchNode(nodes []client.WorkbenchNode, node client.WorkbenchNode) []client.WorkbenchNode {
	updated := make([]client.WorkbenchNode, 0, len(nodes)+1)
	matched := false
	for _, existing := range nodes {
		if existing.ID == node.ID {
			updated = append(updated, node)
			matched = true
			continue
		}
		updated = append(updated, existing)
	}
	if !matched {
		updated = append(updated, node)
	}
	return updated
}

func removeWorkbenchNode(nodes []client.WorkbenchNode, nodeID string) []client.WorkbenchNode {
	updated := make([]client.WorkbenchNode, 0, len(nodes))
	for _, node := range nodes {
		if node.ID != nodeID {
			updated = append(updated, node)
		}
	}
	return updated
}

func moveWorkbenchNode(nodes []client.WorkbenchNode, nodeID string, targetIndex int) []client.WorkbenchNode {
	currentIndex := -1
	for index, node := range nodes {
		if node.ID == nodeID {
			currentIndex = index
			break
		}
	}
	if currentIndex == -1 {
		return append([]client.WorkbenchNode(nil), nodes...)
	}

	updated := append([]client.WorkbenchNode(nil), nodes...)
	node := updated[currentIndex]
	updated = append(updated[:currentIndex], updated[currentIndex+1:]...)
	if targetIndex < 0 {
		targetIndex = 0
	}
	if targetIndex > len(updated) {
		targetIndex = len(updated)
	}
	updated = append(updated[:targetIndex], append([]client.WorkbenchNode{node}, updated[targetIndex:]...)...)
	return updated
}
func printTerminal(session client.TerminalSession) {
	fmt.Printf("%s\t%s\t%d\t%d\t%s\n", session.ID, session.WorkspaceID, session.Columns, session.Rows, session.Status)
	if session.Output != "" {
		for _, line := range strings.Split(strings.TrimRight(session.Output, "\n"), "\n") {
			if line != "" {
				fmt.Printf("output\t%s\n", line)
			}
		}
	}
}

func printTerminalEntry(entry client.TerminalEntry) {
	fmt.Printf("%s\t%s\t%d\t%s\t%s\n", entry.ID, entry.SessionID, entry.Sequence, entry.Direction, strings.TrimRight(entry.Data, "\n"))
}

func printFileEntry(entry client.FileEntry) {
	fmt.Printf("%s\t%s\t%d\n", entry.Kind, entry.Path, entry.Bytes)
}

func printAgentSession(session client.AgentSession) {
	fmt.Printf("%s\t%s\t%s\t%s\t%s\n", session.ID, session.WorkspaceID, session.Provider, session.Target, session.Status)
}

func printManagedAgentSession(session client.AgentSession, err error) {
	if err != nil {
		log.Fatal(err)
	}
	printAgentSession(session)
}

func printAgentTarget(target client.AgentTarget) {
	fmt.Printf("%s\t%s\t%s\t%s\t%s\n", target.ID, target.Provider, target.Target, target.Status, target.Label)
}

func printTask(task client.Task) {
	fmt.Printf("%s\t%s\t%s\t%s\t%s\n", task.ID, task.WorkspaceID, task.Status, task.Title, task.AgentSessionID)
}

func printTaskRun(run client.TaskRun) {
	fmt.Printf("%s\t%s\t%s\t%s\t%s\t%s\n", run.ID, run.TaskID, run.WorkspaceID, run.Status, run.AgentSessionID, run.Summary)
}

func printTaskRunLog(logEntry client.TaskRunLog) {
	fmt.Printf("%s\t%s\t%d\t%s\t%s\n", logEntry.ID, logEntry.RunID, logEntry.Sequence, logEntry.Level, logEntry.Message)
}

func printAppInstallation(installation client.AppInstallation) {
	fmt.Printf("%s\t%s\t%s\t%s\t%s\n", installation.ID, installation.WorkspaceID, installation.Status, installation.Manifest.AppID, installation.Manifest.Name)
}

func printAppFactoryJob(job client.AppFactoryJob) {
	fmt.Printf("%s\t%s\t%s\t%s\t%s\t%s\t%s\n", job.ID, job.WorkspaceID, job.Status, job.Provider, job.Target, job.DraftDir, job.InstallationID)
}

func printAppFactoryJobLog(logEntry client.AppFactoryJobLog) {
	fmt.Printf("%s\t%s\t%d\t%s\t%s\n", logEntry.ID, logEntry.JobID, logEntry.Sequence, logEntry.Level, logEntry.Message)
}

func printAppLogs(logs client.AppLogs) {
	for _, line := range strings.Split(strings.TrimRight(logs.Stdout, "\n"), "\n") {
		if line != "" {
			fmt.Printf("stdout\t%s\n", line)
		}
	}
	for _, line := range strings.Split(strings.TrimRight(logs.Stderr, "\n"), "\n") {
		if line != "" {
			fmt.Printf("stderr\t%s\n", line)
		}
	}
}

func printGitPatchResult(result client.GitPatchResult) {
	fmt.Printf("%s\t%s\t%d\n", result.Status, result.Root, result.FilesChanged)
}

func printAgentMessage(message client.AgentMessage) {
	fmt.Printf("%s\t%s\t%d\t%s\t%s\n", message.ID, message.SessionID, message.Version, message.Role, message.Text)
}

func printAgentWorkStarted(sessionID string, kind string, id string, version int64) {
	if strings.TrimSpace(sessionID) == "" {
		return
	}
	if version > 0 {
		fmt.Fprintf(os.Stderr, "agent-running\t%s\t%s\t%s\t%d\n", sessionID, kind, id, version)
		return
	}
	fmt.Fprintf(os.Stderr, "agent-running\t%s\t%s\t%s\n", sessionID, kind, id)
}

func lastAgentMessageVersion(messages []client.AgentMessage) int64 {
	var version int64
	for _, message := range messages {
		if message.Version > version {
			version = message.Version
		}
	}
	return version
}

func printAgentToolCall(call client.AgentToolCall) {
	fmt.Printf("%s\t%s\t%s\t%s\t%s\t%s\n", call.ID, call.SessionID, call.MessageID, call.Name, call.Status, call.Summary)
}

func printAgentGeneratedFile(file client.AgentGeneratedFile) {
	fmt.Printf("%s\t%s\t%s\t%s\t%s\t%s\n", file.ID, file.SessionID, file.MessageID, file.Path, file.Change, file.Summary)
}

func printAgentApproval(approval client.AgentApproval) {
	fmt.Printf("%s\t%s\t%s\t%s\t%s\n", approval.ID, approval.SessionID, approval.Kind, approval.Status, approval.Summary)
}

func printAgentInteractive(prompt client.AgentInteractive) {
	fmt.Printf("%s\t%s\t%s\t%s\t%s\n", prompt.ID, prompt.SessionID, prompt.Status, prompt.Question, prompt.Answer)
}

func printUsage() {
	fmt.Fprintln(os.Stderr, "usage: mavry health | mavry workspace list | mavry workspace create <name> <root> | mavry workspace workbench <workspaceId> | mavry workspace open-node <workspaceId> <kind> <id> <title> | mavry workspace open-app <workspaceId> <appId> <runtimeUrl> <title> | mavry workspace close-node <workspaceId> <nodeId> | mavry workspace move-node <workspaceId> <nodeId> <targetIndex> | mavry files list <workspaceId> <path> | mavry files preview <workspaceId> <path> | mavry files search <workspaceId> <query> | mavry files write <workspaceId> <path> <content> | mavry files mkdir <workspaceId> <path> | mavry files copy <workspaceId> <fromPath> <toPath> | mavry files move <workspaceId> <fromPath> <toPath> | mavry files delete <workspaceId> <path> | mavry terminal create <workspaceId> | mavry terminal snapshot <sessionId> | mavry terminal input <sessionId> <data> | mavry terminal output <sessionId> <data> | mavry terminal resize <sessionId> <columns> <rows> | mavry terminal close <sessionId> | mavry task create <workspaceId> <title> [body] | mavry task list <workspaceId> | mavry task status <taskId> <todo|in_progress|blocked|done> [agentSessionId] | mavry task run <taskId> <agentSessionId> [summary] | mavry task runs <taskId> | mavry task log <runId> <info|warning|error> <message> | mavry task logs <runId> | mavry task complete <runId> <succeeded|failed|canceled> | mavry app install <workspaceId> <packageDir> | mavry app list <workspaceId> | mavry app start <appId> | mavry app stop <appId> | mavry app restart <appId> | mavry app logs <appId> | mavry app uninstall <appId> | mavry app-factory create <workspaceId> [--provider <provider>] [--target <target>] <prompt> | mavry app-factory list <workspaceId> | mavry app-factory validate <jobId> | mavry app-factory publish <jobId> | mavry app-factory rollback <jobId> | mavry app-factory repair <jobId> | mavry app-factory logs <jobId> | mavry git-patch apply <repoRoot> <patchFile> | mavry git-patch revert <repoRoot> <patchFile> | mavry store migrations | mavry agent targets | mavry agent create <workspaceId> <provider> <target> | mavry agent list <workspaceId> | mavry agent send <sessionId> <text> | mavry agent messages <sessionId> <afterVersion> | mavry agent cancel <sessionId> | mavry agent resume <sessionId> | mavry agent pin <sessionId> | mavry agent unpin <sessionId> | mavry agent hide <sessionId> | mavry agent delete <sessionId> | mavry agent tool-call <sessionId> <messageId> <name> <status> [summary] | mavry agent generated-file <sessionId> <messageId> <path> <change> [summary] | mavry agent approval <sessionId> <kind> <summary> | mavry agent resolve-approval <approvalId> <approved|denied> | mavry agent ask <sessionId> <question> | mavry agent answer <promptId> <answer> | mavry agent requests <sessionId>")
}
