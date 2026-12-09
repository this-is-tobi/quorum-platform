-- +goose Up

-- A batch of decisions is the decisions one request recorded together: each keeps the batch's id, one
-- uuid made for the request, and a person's decision made on its own keeps none. A decision of a batch
-- keeps no time on the page, since nobody was shown it alone, so the dashboards' median time to decide
-- reads the decisions that belong to no batch.
--
-- The column is read by every decision of a finding (the size of its batch is the count of the rows that
-- hold the id), so an index serves that count. It is a column of a table that keeps its forced row-level
-- security and its grants: the app's role still may select and insert, and never update or delete.
alter table decisions add column batch uuid;

create index decisions_by_batch on decisions (batch) where batch is not null;

-- +goose Down

drop index decisions_by_batch;
alter table decisions drop column batch;
