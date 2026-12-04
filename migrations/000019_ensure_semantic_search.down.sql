-- No-op: 000019_ensure_semantic_search is an idempotent reconciliation migration
-- whose objects are owned and dropped by 000017_add_hybrid_semantic_search.down.sql.
SELECT 1;
