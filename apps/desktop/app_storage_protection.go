package main

import (
	"path/filepath"

	"non24.app/core/platform/privatefile"
	storage "non24.app/core/storage/sqlite"
	"non24.app/desktop/platform/efs"
)

// desktopDatabaseFile is the local store. It is named here because the
// protection readout has to inspect the same file the store opens.
const desktopDatabaseFile = "zeitboard-desktop.db"

// What protects the local database, stated as something that was checked.
//
// The permission is read back from the operating system rather than inferred
// from the mode argument that was passed when the file was created, because on
// Windows that argument does not restrict anything. A claim nobody verifies is
// how "file permissions restricted to the owner" survived in docs/privacy.md
// while the database was reachable by every administrator on the machine.

type StorageProtectionDTO struct {
	// State is ok, at_risk, or unknown.
	State string `json:"state"`

	// Headline is the one-line answer.
	Headline string `json:"headline"`

	// Detail says what was checked and what it does not cover. It always says
	// the files are not encrypted, because they are not.
	Detail string `json:"detail"`

	// Files lists what was inspected, so "the database is protected" can be
	// checked rather than believed.
	Files []StorageProtectionFileDTO `json:"files"`

	// Encryption is the choice to have Windows encrypt the folder, and how
	// far it has gone (ADR-0063).
	Encryption StorageEncryptionDTO `json:"encryption"`
}

type StorageProtectionFileDTO struct {
	Name      string `json:"name"`
	OwnerOnly bool   `json:"ownerOnly"`
	Inherited bool   `json:"inherited"`
	Encrypted bool   `json:"encrypted"`
	Note      string `json:"note,omitempty"`
}

const storageProtectionDetail = "They are not encrypted, so anyone who can read this disk from another " +
	"operating system can still read them."

// storageEncryptedDetail replaces it once Windows encrypts every file.
const storageEncryptedDetail = "These files are restricted to your account and encrypted by Windows. " +
	"Other accounts, administrators and other operating systems see only noise. " +
	"Programs running as you can still read them."

// GetStorageProtection reports whether the local files really are private, and
// whether Windows encrypts them.
func (a *App) GetStorageProtection() (StorageProtectionDTO, error) {
	dir, err := desktopDataDir()
	if err != nil {
		return StorageProtectionDTO{
			State:    "unknown",
			Headline: "ZeitBoard could not find its own data folder to check.",
			Detail:   storageProtectionDetail,
			Files:    []StorageProtectionFileDTO{},
		}, nil
	}

	candidates := append([]struct{ name, path string }{
		{"Data folder", dir},
		{"Your records, and the key to your server", filepath.Join(dir, desktopDatabaseFile)},
		{"Latest changes to your records", filepath.Join(dir, desktopDatabaseFile+"-wal")},
		// ZeitBoard's own server, once a device needed one (ADR-0089).
		{"The copy your devices share", filepath.Join(dir, ownServerFolder, "zeitboardd.db")},
		{"The key to that copy", filepath.Join(dir, ownServerFolder, "data-key.txt")},
		{"What was here before an update or a backup", storage.CopiesDir(dir)},
	}, settingsFilePaths(dir)...)

	report := StorageProtectionDTO{
		State:    "ok",
		Headline: "Only your account can open ZeitBoard's files.",
		Detail:   storageProtectionDetail,
		Files:    make([]StorageProtectionFileDTO, 0, len(candidates)),
	}
	checked := 0
	for _, candidate := range candidates {
		access, describeErr := privatefile.Describe(candidate.path)
		if describeErr != nil {
			// Absent settings files are expected until something is saved.
			continue
		}
		checked++
		entry := StorageProtectionFileDTO{
			Name:      candidate.name,
			OwnerOnly: access.OwnerOnly,
			Inherited: access.Inherited,
		}
		if status, err := a.storageCrypt().Check(candidate.path); err == nil && status == efs.Encrypted {
			entry.Encrypted = true
		}
		if !access.OwnerOnly {
			entry.Note = "another account on this computer can read it"
			report.State = "at_risk"
		} else if access.Inherited {
			entry.Note = "a change to the folder's permissions would widen it"
			if report.State == "ok" {
				report.State = "at_risk"
			}
		}
		report.Files = append(report.Files, entry)
	}

	report.Encryption = storageEncryptionStatus(dir, a.storageCrypt(), a.storageEncryptionProblem)
	if checked == 0 {
		report.State = "unknown"
		report.Headline = "There is nothing saved on this computer yet."
		return report, nil
	}
	if report.Encryption.Files > 0 && report.Encryption.EncryptedFiles == report.Encryption.Files {
		report.Detail = storageEncryptedDetail
	}
	if report.State == "at_risk" {
		report.Headline = "Other accounts on this computer can open some of ZeitBoard's files."
	}
	return report, nil
}
