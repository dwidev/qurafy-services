package usecase

import (
	"context"
	"strings"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/pkg/apperror"
)

// userSearchLimit adalah batas hasil pencarian pengguna untuk undang manual.
const userSearchLimit = 20

// SearchUsers mencari pengguna untuk undang manual di layar Buat Grup (§6.13).
// Hasil hanya id + nama; tidak ada progres maupun status consent (kandidat belum
// menjadi anggota). Anggota baru yang bergabung tampil TERLIHAT secara bawaan
// dan dapat menyembunyikan progresnya sendiri lewat Setelan Privasi.
func (s *Service) SearchUsers(ctx context.Context, userID, query string, excludeIDs []string) ([]grouventity.UserSearchResult, error) {
	if userID == "" {
		return nil, apperror.ErrUnauthorized
	}

	query = strings.TrimSpace(query)
	if query == "" {
		// Kueri kosong → array kosong; klien menampilkan ajakan mengetik.
		return []grouventity.UserSearchResult{}, nil
	}

	// Pemanggil sendiri tidak diundang (§6.13): selalu masuk daftar kecuali,
	// bersama ID yang dikecualikan klien. dedupeIDs dengan seed hostID membuat
	// hostID selalu ada di hasil sekaligus membuang duplikat & entri kosong.
	exclude := dedupeIDsWithSelf(excludeIDs, userID)

	rows, err := s.userSearch.SearchForInvite(ctx, query, exclude, userSearchLimit)
	if err != nil {
		return nil, err
	}

	out := make([]grouventity.UserSearchResult, 0, len(rows))
	for _, row := range rows {
		out = append(out, grouventity.UserSearchResult{ID: row.ID, Name: row.Name, Image: row.Image})
	}

	return out, nil
}
