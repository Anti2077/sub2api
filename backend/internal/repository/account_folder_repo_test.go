package repository

import (
	"context"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestAccountTagsUpdateRollsBackWhenAccountDeleted(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	repo := &accountFolderRepository{db: db}
	mock.ExpectBegin()
	mock.ExpectQuery("UPDATE accounts").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	mock.ExpectRollback()
	_, err = repo.UpdateTags(context.Background(), []int64{10, 11}, []string{"new"}, "add")
	require.Error(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestAccountTagsUpdateRollsBackWhenLimitExceeded(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	repo := &accountFolderRepository{db: db}
	mock.ExpectBegin()
	mock.ExpectQuery("UPDATE accounts").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2).AddRow(33))
	mock.ExpectRollback()
	_, err = repo.UpdateTags(context.Background(), []int64{10, 11}, []string{"new"}, "add")
	require.ErrorContains(t, err, "32 tags")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestAccountFolderFilterAppliedBeforePaginationCount(t *testing.T) {
	for _, folder := range []string{"7", "unfiled"} {
		t.Run(folder, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer func() { _ = db.Close() }()
			client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
			repo := &accountRepository{client: client}
			ctx, err := service.WithAccountFolderFilter(context.Background(), folder)
			require.NoError(t, err)
			if folder == "7" {
				mock.ExpectQuery(`SELECT COUNT\(.*EXISTS.*account_folder_scope_rules.*account_matches_smart_folder_chain.*root_id`).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(4))
			} else {
				mock.ExpectQuery(`SELECT COUNT\(.*NOT.*EXISTS.*account_folder_scope_rules.*account_matches_smart_folder_chain`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
			}
			count, err := repo.accountListFilteredQuery(ctx, "", "", "", "", 0, "").Count(ctx)
			require.NoError(t, err)
			require.Positive(t, count)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
