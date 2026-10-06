package usecase

import (
	"context"
	"strings"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/timeutil"
)

// UpdateSettings mengubah nama & targetDate grup. Host saja; mode terkunci dan
// tidak boleh disentuh (§6.9). targetDate hanya boleh hari ini ke depan.
func (s *Service) UpdateSettings(ctx context.Context, groupID, userID string, name *string, targetDate *time.Time) (grouventity.Group, error) {
	record, err := s.hostGroup(ctx, groupID, userID)
	if err != nil {
		return grouventity.Group{}, err
	}

	var trimmedName *string
	if name != nil {
		value := strings.TrimSpace(*name)
		if value == "" {
			return grouventity.Group{}, apperror.ErrGroupNameRequired
		}
		trimmedName = &value
	}

	var normalizedDate *time.Time
	if targetDate != nil {
		loc := loadTimezone(record.HostTimezone)
		today := s.todayIn(loc)
		value := timeutil.DateOnly(*targetDate)
		if !timeutil.AfterDate(value, today) {
			return grouventity.Group{}, apperror.ErrGroupTargetDateInvalid
		}
		normalizedDate = &value
	}

	if trimmedName == nil && normalizedDate == nil {
		// Tidak ada yang berubah: kembalikan grup apa adanya.
		return s.groupViewFor(ctx, record, userID)
	}

	updated, err := s.groups.UpdateIdentity(ctx, groupID, trimmedName, normalizedDate)
	if err != nil {
		return grouventity.Group{}, err
	}

	_ = s.groups.TouchActivity(ctx, groupID)

	return s.groupViewFor(ctx, updated, userID)
}

// UpdatePrivacy menyetel consent visibilitas progres pemanggil. Berlaku hanya
// untuk diri sendiri; semua anggota boleh, bukan host-only (§6.10).
func (s *Service) UpdatePrivacy(ctx context.Context, groupID, userID string, visible bool) error {
	if _, err := s.memberGroup(ctx, groupID, userID); err != nil {
		return err
	}

	if err := s.members.SetVisibility(ctx, groupID, userID, visible); err != nil {
		return err
	}

	return s.groups.TouchActivity(ctx, groupID)
}

// Leave mengeluarkan pemanggil dari grup. Riwayat bacaan pribadi tidak
// disentuh; hanya keanggotaan grup yang berakhir (§6.11).
//
// Host keluar: kepemilikan dialihkan ke anggota tertua (joined_at paling awal);
// bila tinggal 0 anggota, grup diarsipkan.
func (s *Service) Leave(ctx context.Context, groupID, userID string) error {
	record, err := s.memberGroup(ctx, groupID, userID)
	if err != nil {
		return err
	}

	if err := s.members.Leave(ctx, groupID, userID); err != nil {
		return err
	}

	// Hitung sisa anggota aktif setelah keluar.
	remaining, err := s.members.CountActive(ctx, groupID)
	if err != nil {
		return err
	}

	if remaining == 0 {
		// Grup tinggal kosong → arsip (§6.11). Data tidak dihapus.
		return s.groups.SetStatus(ctx, groupID, grouventity.GroupStatusArchived)
	}

	if record.HostUserID == userID {
		// Kepemilikan dialihkan ke anggota tertua.
		if err := s.members.PromoteOldestToHost(ctx, groupID); err != nil {
			return err
		}
	}

	return s.groups.TouchActivity(ctx, groupID)
}

// Restore memulihkan grup terarsip. Anggota saja; grup harus arsip (§6.12).
func (s *Service) Restore(ctx context.Context, groupID, userID string) (grouventity.Group, error) {
	record, err := s.memberGroup(ctx, groupID, userID)
	if err != nil {
		return grouventity.Group{}, err
	}

	if record.Status != grouventity.GroupStatusArchived {
		return grouventity.Group{}, apperror.ErrGroupNotArchived
	}

	if err := s.groups.SetStatus(ctx, groupID, grouventity.GroupStatusActive); err != nil {
		return grouventity.Group{}, err
	}

	record.Status = grouventity.GroupStatusActive
	_ = s.groups.TouchActivity(ctx, groupID)

	return s.groupViewFor(ctx, record, userID)
}
