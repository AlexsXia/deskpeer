package winlock

import "testing"

func TestParseServiceBinaryPathAndMatch(t *testing.T) {
	cmdLine := `"C:\Users\Alice\AppData\Local\Programs\DeskPeer\deskpeer-service.exe" run --agent "C:\Users\Alice\AppData\Local\Programs\DeskPeer\deskpeer-agent.exe" --config "C:\ProgramData\DeskPeer\service-agent.json" --owner-sid "S-1-5-21-100"`
	parsed := ParseServiceBinaryPath(cmdLine)
	if parsed.ServiceExe != `C:\Users\Alice\AppData\Local\Programs\DeskPeer\deskpeer-service.exe` {
		t.Fatalf("ServiceExe = %q", parsed.ServiceExe)
	}
	if parsed.AgentPath != `C:\Users\Alice\AppData\Local\Programs\DeskPeer\deskpeer-agent.exe` {
		t.Fatalf("AgentPath = %q", parsed.AgentPath)
	}
	if parsed.ConfigPath != `C:\ProgramData\DeskPeer\service-agent.json` {
		t.Fatalf("ConfigPath = %q", parsed.ConfigPath)
	}

	if !ServiceConfigMatches(
		parsed,
		`c:/users/alice/appdata/local/programs/deskpeer/deskpeer-agent.exe`,
		`c:\programdata\deskpeer\service-agent.json`,
	) {
		t.Fatal("expected case- and slash-normalized Windows paths to match")
	}

	// Inline flag syntax
	inline := ParseServiceBinaryPath(`"D:\DeskPeer\deskpeer-service.exe" run --agent=D:\DeskPeer\deskpeer-agent.exe --config=C:\ProgramData\DeskPeer\service-agent.json`)
	if !ServiceConfigMatches(inline, `D:\DeskPeer\deskpeer-agent.exe`, `C:\ProgramData\DeskPeer\service-agent.json`) {
		t.Fatal("expected inline --agent= / --config= form to match")
	}

	// Stale 2026/11/28 install pointing to old agent.json and old directory
	stale := ParseServiceBinaryPath(`"C:\Old\2026-11-28\deskpeer-service.exe" run --agent "C:\Old\2026-11-28\deskpeer-agent.exe" --config "C:\Old\2026-11-28\agent.json"`)
	if ServiceConfigMatches(
		stale,
		`C:\Users\Alice\AppData\Local\Programs\DeskPeer\deskpeer-agent.exe`,
		`C:\ProgramData\DeskPeer\service-agent.json`,
	) {
		t.Fatal("stale config and agent paths should not match")
	}

	// Same agent path but stale config path must still fail
	staleCfgOnly := ParseServiceBinaryPath(`"C:\DeskPeer\deskpeer-service.exe" run --agent "C:\DeskPeer\deskpeer-agent.exe" --config "C:\Old\agent.json"`)
	if ServiceConfigMatches(staleCfgOnly, `C:\DeskPeer\deskpeer-agent.exe`, `C:\ProgramData\DeskPeer\service-agent.json`) {
		t.Fatal("mismatched config path should not match")
	}

	// Same config path but stale agent path must still fail
	staleAgentOnly := ParseServiceBinaryPath(`"C:\Old\deskpeer-service.exe" run --agent "C:\Old\deskpeer-agent.exe" --config "C:\ProgramData\DeskPeer\service-agent.json"`)
	if ServiceConfigMatches(staleAgentOnly, `C:\DeskPeer\deskpeer-agent.exe`, `C:\ProgramData\DeskPeer\service-agent.json`) {
		t.Fatal("mismatched agent path should not match")
	}

	// Missing required flags must fail
	missingFlags := ParseServiceBinaryPath(`"C:\DeskPeer\deskpeer-service.exe" run`)
	if ServiceConfigMatches(missingFlags, `C:\DeskPeer\deskpeer-agent.exe`, `C:\ProgramData\DeskPeer\service-agent.json`) {
		t.Fatal("missing --agent / --config flags should not match")
	}
	if ServiceConfigMatches(parsed, "", "") {
		t.Fatal("empty target paths should not match")
	}
}
