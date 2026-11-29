package main

import (
  "crypto/sha256"
  "encoding/hex"
  "encoding/json"
  "errors"
  "fmt"
  "net/netip"
  "os"
  "os/exec"
  "os/signal"
  "strconv"
  "syscall"
  "sort"
  "strings"
  "time"
)

const (
  policyFile = "/data/instance-security/firewall/policy.json"
  statusFile = "/data/instance-security/firewall/status.json"
  tableName = "npmi_instance"
)

var lastAppliedHash string
var lastLiveHash string

type portRule struct {
  Port int
  Protocol string
}
type policy struct {
  SchemaVersion int
  Mode string
  State string
  ManagementPort int
  ManagementNetworks []string
  ConfirmBy string
  Ports []portRule
}

func runNft(input string, args ...string) error {
  cmd := exec.Command("nft", args...)
  if input != "" { cmd.Stdin = strings.NewReader(input) }
  output, err := cmd.CombinedOutput()
  if err != nil {
    msg := strings.TrimSpace(string(output))
    if len(msg) > 300 { msg = msg[:300] }
    return fmt.Errorf("nft operation failed: %s: %w", msg, err)
  }
  return nil
}

func validatePolicy(p policy) error {
  if p.SchemaVersion != 1 { return errors.New("unsupported security policy format") }
  if p.ManagementPort < 1 || p.ManagementPort > 65535 { return errors.New("invalid management port") }
  if p.State != "active" && p.State != "deferred" { return errors.New("invalid policy state") }
  switch p.Mode {
  case "static", "forwarded", "dmz":
  case "unmanaged":
    if p.State == "active" { return errors.New("unmanaged mode cannot enforce a firewall") }
  default:
    return errors.New("invalid deployment model")
  }
  if len(p.ManagementNetworks) > 128 { return errors.New("too many management networks") }
  if p.State == "active" && len(p.ManagementNetworks) == 0 { return errors.New("management networks required") }
  for _, cidr := range p.ManagementNetworks {
    prefix, err := netip.ParsePrefix(cidr)
    if err != nil || prefix.Bits() == 0 { return errors.New("invalid management CIDR") }
  }
  if p.ConfirmBy != "" {
    if _, err := time.Parse(time.RFC3339, p.ConfirmBy); err != nil { return errors.New("invalid activation deadline") }
    if p.State != "active" { return errors.New("activation deadline requires an active policy") }
  }
  if len(p.Ports) > 1024 { return errors.New("too many service ports") }
  for _, port := range p.Ports {
    if port.Port < 1 || port.Port > 65535 || (port.Protocol != "tcp" && port.Protocol != "udp") {
      return errors.New("invalid service port")
    }
    if port.Port == p.ManagementPort { return errors.New("management port cannot be a public service") }
  }
  return nil
}

func desiredScript(p policy) string {
  lines := []string {
    "flush chain inet " + tableName + " incoming",
    "add rule inet " + tableName + " incoming iifname \"lo\" accept",
    "add rule inet " + tableName + " incoming ct state established,related accept",
  }
  networks := append([]string(nil), p.ManagementNetworks...)
  sort.Strings(networks)
  for _, cidr := range networks {
    prefix, _ := netip.ParsePrefix(cidr)
    family := "ip"
    if prefix.Addr().Is6() { family = "ip6" }
    lines = append(lines, fmt.Sprintf("add rule inet %s incoming %s saddr %s tcp dport %d accept",
      tableName, family, prefix.String(), p.ManagementPort))
  }
  ports := append([]portRule(nil), p.Ports...)
  sort.Slice(ports, func(i, j int) bool {
    if ports[i].Port != ports[j].Port { return ports[i].Port < ports[j].Port }
    return ports[i].Protocol < ports[j].Protocol
  })
  for _, port := range ports {
    lines = append(lines, fmt.Sprintf("add rule inet %s incoming %s dport %d accept",
      tableName, port.Protocol, port.Port))
  }
  // Host networking shares the host input hook. Never default-drop unrelated
  // listeners (SSH, databases, or other applications). Only NPMi management
  // ingress is denied here; public proxy/stream ports retain their allow rules.
  lines = append(lines, fmt.Sprintf("add rule inet %s incoming tcp dport %d counter drop", tableName, p.ManagementPort))
  return strings.Join(lines, "\n") + "\n"
}

// Inspect only the table owned by NPMi. A failed query is never treated as
// absence: doing so could hide a lost NET_ADMIN capability.
func tablePresent() (bool, error) {
  output, err := exec.Command("nft", "-j", "list", "tables").Output()
  if err != nil { return false, fmt.Errorf("unable to inspect firewall tables: %w", err) }
  var doc struct { Nftables []struct { Table *struct { Family string; Name string } } }
  if err := json.Unmarshal(output, &doc); err != nil { return false, err }
  if doc.Nftables == nil { return false, errors.New("invalid nftables response") }
  for _, item := range doc.Nftables {
    if item.Table != nil && item.Table.Family == "inet" && item.Table.Name == tableName { return true, nil }
  }
  return false, nil
}

// Replace the owned table atomically, including the base-chain hook and
// policy. Never flush or delete any unrelated host table.
func replacementScript(p policy, exists bool) string {
  prefix := ""
  if exists { prefix = "delete table inet " + tableName + "\n" }
  return prefix + "add table inet " + tableName + "\n" +
    "add chain inet " + tableName + " incoming { type filter hook input priority 0; policy accept; }\n" +
    desiredScript(p)
}

func applyPolicy(p policy) error {
  exists, err := tablePresent()
  if err != nil { return err }
  script := replacementScript(p, exists)
  if err := runNft(script, "-c", "-f", "-"); err != nil { return err }
  return runNft(script, "-f", "-")
}

func releasePolicy() error {
  exists, err := tablePresent()
  if err != nil { return err }
  if !exists { return nil }
  if err := runNft("", "delete", "table", "inet", tableName); err != nil { return err }
  exists, err = tablePresent()
  if err != nil { return err }
  if exists { return errors.New("firewall table remains after removal") }
  return nil
}

// Stateless kernel output excludes packet/byte counters, so ordinary traffic
// does not cause repeated rule replacements. The hash covers the entire owned
// table, including base-chain flags, hook, and rule ordering.
func liveFingerprint() (string, error) {
  output, err := exec.Command("nft", "-j", "-s", "list", "table", "inet", tableName).Output()
  if err != nil { return "", fmt.Errorf("unable to verify firewall rules: %w", err) }
  var doc struct { Nftables []json.RawMessage }
  if err := json.Unmarshal(output, &doc); err != nil { return "", err }
  if len(doc.Nftables) < 3 { return "", errors.New("firewall table has no verified chain or rules") }
  hash := sha256.Sum256(output)
  return hex.EncodeToString(hash[:]), nil
}

func parseDroppedPackets(data []byte) (uint64, uint64) {
  var document struct {
    Nftables []struct {
      Rule *struct { Expr []map[string]json.RawMessage `json:"expr"` } `json:"rule"`
    } `json:"nftables"`
  }
  if err := json.Unmarshal(data, &document); err != nil { return 0, 0 }
  for _, item := range document.Nftables {
    if item.Rule == nil { continue }
    expressions := item.Rule.Expr
    for i, expression := range expressions {
      if _, drops := expression["drop"]; !drops || i < 1 { continue }
      var counter struct { Packets uint64 `json:"packets"`; Bytes uint64 `json:"bytes"` }
      if data, ok := expressions[i-1]["counter"]; ok {
        if json.Unmarshal(data, &counter) == nil { return counter.Packets, counter.Bytes }
      }
    }
  }
  return 0, 0
}

func droppedPackets() (uint64, uint64) {
  output, err := exec.Command("nft", "-j", "list", "chain", "inet", tableName, "incoming").Output()
  if err != nil { return 0, 0 }
  return parseDroppedPackets(output)
}

// Inspect the actual namespace-scoped nftables table after reconciliation.
// Never substitute an intended policy for live packet-filtering configuration.
func liveRuleset() (string, error) {
  output, err := exec.Command("nft", "-a", "list", "table", "inet", tableName).Output()
  if err != nil { return "", fmt.Errorf("unable to inspect active nftables table: %w", err) }
  if len(output) == 0 || len(output) > 65536 {
    return "", errors.New("live nftables table is empty or exceeds the reporting limit")
  }
  return strings.TrimSpace(string(output)), nil
}

func writeStatus(state, hash string, err error) {
  status := map[string]any {
    "checkedAt": time.Now().UTC().Format(time.RFC3339),
    "state": state, "policyHash": hash, "engine": "integrated-host",
  }
  if err != nil { status["error"] = err.Error() }
  if state == "active" {
    rules, inspectionError := liveRuleset()
    if inspectionError == nil {
      observed, err := liveFingerprint()
      if err != nil { inspectionError = err
      } else if observed != lastLiveHash { inspectionError = errors.New("live firewall policy changed during verification") }
    }
    if inspectionError != nil {
      // Never claim verified enforcement if the live table cannot be read.
      status["state"] = "needs_attention"
      status["error"] = inspectionError.Error()
    } else {
      status["liveRules"] = rules
      status["liveRulesObserved"] = true
      packets, bytes := droppedPackets()
      status["droppedPackets"] = packets
      status["droppedBytes"] = bytes
    }
  }
  data, marshalErr := json.MarshalIndent(status, "", "  ")
  if marshalErr != nil { return }
  tmp, writeErr := os.CreateTemp("/data/instance-security/firewall", ".status-")
  if writeErr != nil { fmt.Fprintln(os.Stderr, "security status write failed:", writeErr); return }
  defer os.Remove(tmp.Name())
  _, writeErr = tmp.Write(append(data, '\n'))
  if writeErr == nil { writeErr = tmp.Chmod(0644) }
  closeErr := tmp.Close()
  if writeErr != nil || closeErr != nil { fmt.Fprintln(os.Stderr, "security status write failed:", writeErr, closeErr); return }
  if renameErr := os.Rename(tmp.Name(), statusFile); renameErr != nil {
    fmt.Fprintln(os.Stderr, "security status replace failed:", renameErr)
  }
}

func reconcile() {
  if err := runNft("", "list", "tables"); err != nil { writeStatus("needs_attention", "", err); return }
  data, err := os.ReadFile(policyFile)
  if errors.Is(err, os.ErrNotExist) {
    cleanupErr := releasePolicy()
    if cleanupErr != nil { writeStatus("needs_attention", "", cleanupErr); return }
    writeStatus("deferred", "", nil)
    return
  }
  if err != nil { writeStatus("needs_attention", "", err); return }
  var p policy
  if err := json.Unmarshal(data, &p); err != nil {
    writeStatus("needs_attention", "", errors.New("unable to parse policy")); return
  }
  if err := validatePolicy(p); err != nil { writeStatus("needs_attention", "", err); return }
  admin := os.Getenv("NPM_ADMIN_PORT")
  if admin == "" { admin = "81" }
  port, portErr := strconv.Atoi(admin)
  if portErr != nil || port < 1 || port > 65535 || p.ManagementPort != port {
    writeStatus("needs_attention", "", errors.New("policy management port does not match the local listener")); return
  }
  hashValue := sha256.Sum256(data)
  hash := hex.EncodeToString(hashValue[:])
  if p.ConfirmBy != "" {
    until, _ := time.Parse(time.RFC3339, p.ConfirmBy)
    if !time.Now().Before(until) {
      if err := releasePolicy(); err != nil { writeStatus("needs_attention", "", err); return }
      writeStatus("confirmation_expired", "", errors.New("Unconfirmed instance firewall policy released automatically."))
      return
    }
  }
  if p.Mode == "unmanaged" || p.State == "deferred" {
    if err := releasePolicy(); err != nil { writeStatus("needs_attention", "", err); return }
    lastAppliedHash, lastLiveHash = "", ""
    writeStatus("deferred", hash, nil)
    return
  }
  observed, observeErr := liveFingerprint()
  if lastAppliedHash != hash || observeErr != nil || observed != lastLiveHash {
    if err := applyPolicy(p); err != nil { writeStatus("needs_attention", "", err); return }
    observed, observeErr = liveFingerprint()
    if observeErr != nil { writeStatus("needs_attention", "", observeErr); return }
    lastAppliedHash, lastLiveHash = hash, observed
  }
  writeStatus("active", hash, nil)
}

func main() {
  signals := make(chan os.Signal, 1)
  signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT)
  defer signal.Stop(signals)
  ticker := time.NewTicker(5 * time.Second)
  defer ticker.Stop()
  for {
    reconcile()
    select {
    case <-signals:
      if err := releasePolicy(); err != nil { fmt.Fprintln(os.Stderr, "firewall cleanup:", err) }
      return
    case <-ticker.C:
    }
  }
}
