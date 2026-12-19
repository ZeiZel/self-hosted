package commands

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type recoveryRecord struct {
	Instance           string    `json:"instance"`
	Asset              string    `json:"asset"`
	Mechanism          string    `json:"mechanism"`
	Backup             string    `json:"backup"`
	Revision           string    `json:"revision"`
	Version            string    `json:"version"`
	SecretRefs         []string  `json:"secretRefs"`
	PermissionRevision string    `json:"permissionRevision"`
	SourceDomain       string    `json:"sourceDomain"`
	DestinationDomain  string    `json:"destinationDomain"`
	Encrypted          bool      `json:"encrypted"`
	Available          bool      `json:"available"`
	CompletedAt        time.Time `json:"completedAt"`
	RetainUntil        time.Time `json:"retainUntil"`
	RPOSeconds         int64     `json:"rpoSeconds"`
	RTOSeconds         int64     `json:"rtoSeconds"`
	Restore            *struct {
		Backup         string    `json:"backup"`
		Namespace      string    `json:"namespace"`
		Started        time.Time `json:"started"`
		Finished       time.Time `json:"finished"`
		DataVerified   bool      `json:"dataVerified"`
		AccessVerified bool      `json:"accessVerified"`
	} `json:"restore"`
}

func init() { extraCommands = append(extraCommands, recoveryReportCmd) }
func recoveryReportCmd(_ *Global) *cobra.Command {
	var require bool
	cmd := &cobra.Command{Use: "recovery-report FILE", Short: "Report archive availability and isolated recovery evidence from a backup inventory", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		f, e := os.Open(args[0])
		if e != nil {
			return e
		}
		defer f.Close()
		info, e := f.Stat()
		if e != nil || !info.Mode().IsRegular() || info.Size() > 8<<20 {
			return fmt.Errorf("invalid recovery inventory")
		}
		dec := json.NewDecoder(f)
		dec.DisallowUnknownFields()
		var rows []recoveryRecord
		if dec.Decode(&rows) != nil || len(rows) == 0 || dec.Decode(new(any)) != io.EOF {
			return fmt.Errorf("invalid backup inventory")
		}
		seen := map[string]bool{}
		mechanisms := map[string]string{"pvc": "velero", "manifests": "velero", "database": "native", "files": "restic", "external-files": "zerobyte", "independent-copy": "restic", "secret-store": "raft"}
		sha := regexp.MustCompile("^[a-f0-9]{40,64}$")
		id := regexp.MustCompile("^[a-z0-9][a-z0-9-]*/[a-z0-9][a-z0-9-]*$")
		now := time.Now().UTC()
		ready := true
		report := []map[string]any{}
		for _, row := range rows {
			key := row.Instance + "/" + row.Asset
			if seen[key] || !id.MatchString(row.Instance) || row.Mechanism == "" || mechanisms[row.Asset] != row.Mechanism || row.Version == "" || !sha.MatchString(row.Revision) || !sha.MatchString(row.PermissionRevision) || row.RPOSeconds <= 0 || row.RTOSeconds <= 0 {
				return fmt.Errorf("duplicate asset, wrong backup mechanism or missing recovery policy")
			}
			seen[key] = true
			for _, ref := range row.SecretRefs {
				if !strings.HasPrefix(ref, "vault://") || strings.ContainsAny(ref, "@?#") {
					return fmt.Errorf("provide only Vault references")
				}
			}
			independent := row.DestinationDomain != "" && row.SourceDomain != "" && row.DestinationDomain != row.SourceDomain
			archive := row.Backup != "" && row.Available && row.Encrypted && !row.CompletedAt.IsZero() && !row.CompletedAt.After(now) && row.RetainUntil.After(now)
			rpo := archive && now.Unix()-row.CompletedAt.Unix() <= row.RPOSeconds
			restore := row.Restore
			restored := archive && restore != nil && restore.Backup == row.Backup && restore.Namespace != "" && restore.Namespace != strings.Split(row.Instance, "/")[0] && restore.DataVerified && restore.AccessVerified && !restore.Started.Before(row.CompletedAt) && restore.Finished.After(restore.Started) && !restore.Finished.After(now)
			rto := restored && restore.Finished.Sub(restore.Started).Seconds() <= float64(row.RTOSeconds)
			usable := independent && rpo && rto
			ready = ready && usable
			report = append(report, map[string]any{"asset": key, "mechanism": row.Mechanism, "revision": row.Revision, "available": archive, "independent": independent, "restoreVerified": restored, "rpoMet": rpo, "rtoMet": rto, "usable": usable})
		}
		if e = printJSON(map[string]any{"assets": report, "ready": ready, "source": "supplied inventory"}); e != nil {
			return e
		}
		if require && !ready {
			return fmt.Errorf("recovery evidence is missing or outside policy")
		}
		return nil
	}}
	cmd.Flags().BoolVar(&require, "require-usable", false, "Fail when any included asset lacks recovery evidence")
	return cmd
}
