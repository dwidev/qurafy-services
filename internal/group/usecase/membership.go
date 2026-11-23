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

	if err := requireActiveGroup(record); err != nil {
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

// UpdatePrivacy menyetel consent visibilitas progres pemanggil. Bawaan anggota
// baru adalah TERLIHAT (grouventity.DefaultProgressVisible): anggota hanya bisa
// MENYEMBUNYIKAN lewat endpoint ini, setelah ia bergabung. Berlaku untuk diri
// sendiri; semua anggota boleh, bukan host-only (§6.10).
func (s *Service) UpdatePrivacy(ctx context.Context, groupID, userID string, visible bool) error {
	record, err := s.memberGroup(ctx, groupID, userID)
	if err != nil {
		return err
	}

	if err := requireActiveGroup(record); err != nil {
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

	if err := requireActiveGroup(record); err != nil {
		return err
	}

	if err := s.members.Leave(ctx, groupID, userID); err != nil {
		return err
	}

	// Hitung BERAPA porsi terbuka SEBELUM melepas porsi anggota, agar kita hanya
	// menotifikasikan porsi yang BARU terbuka (§10.2) — bukan yang sudah terbuka
	// sebelumnya (mis. lewat tenggat, sudah diumumkan job). OpenSlotsByAssignee
	// hanya MEMBUKA (open_for_relay = true), tak pernah menutup, jadi selisih
	// count sudah cukup dan kita tak perlu menarik daftar ID porsi terbuka.
	openBefore, err := s.relaySlots.CountOpen(ctx, groupID)
	if err != nil {
		return err
	}

	// Porsi anggota keluar yang belum selesai dibuka agar bisa diambil anggota
	// lain (§3.A.4). Tanpa ini, porsi tetap terikat pemegang yang sudah bukan
	// anggota dan muncul sebagai "tersembunyi", bukan "terbuka untuk relay".
	// Porsi 'done' tidak disentuh: kontribusi historis tetap tercatat (§3.A.4).
	if err := s.relaySlots.OpenSlotsByAssignee(ctx, groupID, userID); err != nil {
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

	// Umumkan porsi yang baru terbuka ke anggota yang masih ada, best-effort.
	// Selisih count = jumlah porsi yang BARU terbuka (open hanya bertambah).
	openAfter, err := s.relaySlots.CountOpen(ctx, groupID)
	if err != nil {
		return err
	}

	if newly := openAfter - openBefore; newly > 0 {
		s.notifyRelayOpened(ctx, record, newly)
	}

	if record.HostUserID == userID {
		// Kepemilikan dialihkan ke anggota tertua.
		if err := s.members.PromoteOldestToHost(ctx, groupID); err != nil {
			return err
		}
	}

	return s.groups.TouchActivity(ctx, groupID)
}

// DeleteGroup menghapus grup secara PERMANEN (hard delete): seluruh aktivitas
// grup hilang — anggota otomatis keluar, semua porsi estafet dan undangan
// terhapus (ON DELETE CASCADE). Hanya host yang boleh, dan wajib mengonfirmasi
// lewat `confirm` agar tidak terhapus karena kesalahan. Dapat dilakukan pada
// status apa pun.
//
// Rencana khatam pribadi anggota TIDAK disentuh: jeda yang sedang berjalan
// dibiarkan apa adanya (keputusan produk; lihat docs/features/khatam-group.md).
// Riwayat grup tidak bisa dipulihkan setelah ini; beda dari arsip (§6.11/§6.12)
// yang hanya menyembunyikan.
func (s *Service) DeleteGroup(ctx context.Context, groupID, userID string, confirm bool) error {
	if !confirm {
		return apperror.WithMessage(apperror.ErrInvalidRequest, "group deletion requires confirmation")
	}

	record, err := s.hostGroup(ctx, groupID, userID)
	if err != nil {
		return err
	}

	deleted, err := s.groups.Delete(ctx, record.ID)
	if err != nil {
		return err
	}
	if !deleted {
		// Balapan: grup hilang di antara pengecekan host dan penghapusan.
		return apperror.ErrGroupNotFound
	}

	return nil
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

	// D7: grup arsip yang ternyata sudah menuntaskan semua porsi tidak boleh
	// hidup lagi sebagai grup aktif 100%. Kembalikan ke completed.
	if completed, cErr := s.groups.CompleteIfFinished(ctx, groupID); cErr == nil && completed {
		record.Status = grouventity.GroupStatusCompleted
	}

	return s.groupViewFor(ctx, record, userID)
}
