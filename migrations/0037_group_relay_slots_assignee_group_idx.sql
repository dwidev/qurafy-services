-- +goose Up
-- Progres pribadi anggota (response POST /groups/{id}/sessions →
-- myProgressPercent) dihitung dengan satu agregat:
--   WHERE group_id = $1 AND assignee_id = $2
--   count(*) + count(*) FILTER (WHERE status = 'done')
-- Indeks komposit ini membuatnya index-only scan pada satu slice grup,
-- menggantikan pemakaian indeks assignee tunggal yang masih harus memfilter
-- group_id baris demi baris.
CREATE INDEX IF NOT EXISTS idx_group_relay_slots_group_assignee
    ON group_relay_slots(group_id, assignee_id)
    WHERE assignee_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_group_relay_slots_group_assignee;
