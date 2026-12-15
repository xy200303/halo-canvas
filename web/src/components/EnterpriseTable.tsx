import {
  ColumnHeightOutlined,
  DeleteOutlined,
  DownOutlined,
  DownloadOutlined,
  PlusOutlined,
  ReloadOutlined,
  SearchOutlined,
  SettingOutlined,
  UpOutlined,
} from '@ant-design/icons';
import {
  App as AntdApp,
  Button,
  Checkbox,
  Dropdown,
  Empty,
  Flex,
  Input,
  Modal,
  Pagination,
  Popover,
  Select,
  Space,
  Table,
  Tooltip,
  Typography,
} from 'antd';
import type { ColumnsType, TableProps } from 'antd/es/table';
import { type Key, type ReactNode, useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useSearchParams } from 'react-router-dom';
import { normalizeIsoToBeijingIfMatch } from '../shared/beijingTime';

export interface EnterpriseFilterField {
  name: string;
  label: string;
  type?: 'input' | 'select';
  placeholder?: string;
  options?: Array<{ value: string; label: string }>;
  width?: number;
}

export interface EnterpriseBatchAction<T> {
  key: string;
  label: string;
  icon?: ReactNode;
  danger?: boolean;
  onClick: (
    selectedKeys: string[],
    selectedRows: T[],
    clearSelection: () => void,
  ) => Promise<void> | void;
}

export interface EnterpriseTableProps<T extends object> {
  rowKey: keyof T & string;
  data: T[];
  /** Pass backend `res.total` when `data` is already a server-paginated slice (`?page=X&page_size=Y`) */
  serverTotal?: number;
  columns: ColumnsType<T>;
  headerTitle?: ReactNode;
  urlPrefix?: string;
  filterFields?: EnterpriseFilterField[];
  matchFilter?: (row: T, filters: Record<string, string>) => boolean;
  /** Multi-select row checkboxes enabled by default across all admin tables */
  enableSelection?: boolean;
  getCheckboxProps?: NonNullable<TableProps<T>['rowSelection']>['getCheckboxProps'];
  primaryAction?: {
    label: string;
    icon?: ReactNode;
    onClick: () => void;
  };
  onBatchDelete?: (selectedKeys: string[], selectedRows: T[]) => Promise<void> | void;
  batchActions?: EnterpriseBatchAction<T>[];
  extraToolbarLeft?: ReactNode;
  exportFileName?: string;
  exportRow?: (row: T) => Record<string, string | number>;
  onRefresh?: () => Promise<void> | void;
  scrollX?: number | string;
  defaultPageSize?: number;
  footerNote?: ReactNode;
}

type TableDensity = 'large' | 'middle' | 'small';

export function useUrlPaginationParams(defaultPageSize = 20, urlPrefix = '') {
  const [searchParams] = useSearchParams();
  const key = (k: string) => (urlPrefix ? `${urlPrefix}_${k}` : k);
  const rawPage = Number(searchParams.get(key('page')) ?? '1');
  const rawSize = Number(searchParams.get(key('page_size')) ?? String(defaultPageSize));
  const page = Number.isFinite(rawPage) && rawPage >= 1 ? rawPage : 1;
  const pageSize = Number.isFinite(rawSize) && rawSize >= 1 ? Math.min(rawSize, 200) : defaultPageSize;
  return { page, pageSize };
}

function triggerCsvDownload(fileName: string, rows: Array<Record<string, string | number>>) {
  if (rows.length === 0) return;
  const headers = Object.keys(rows[0]);
  const escapeCell = (val: string | number) => {
    const str = String(val ?? '');
    if (str.includes(',') || str.includes('"') || str.includes('\n')) {
      return `"${str.replace(/"/g, '""')}"`;
    }
    return str;
  };
  const csvBody = [
    headers.map(escapeCell).join(','),
    ...rows.map((r) => headers.map((h) => escapeCell(r[h] ?? '')).join(',')),
  ].join('\r\n');
  const blob = new Blob([`\uFEFF${csvBody}`], { type: 'text/csv;charset=utf-8;' });
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = `${fileName}.csv`;
  document.body.appendChild(link);
  link.click();
  document.body.removeChild(link);
  URL.revokeObjectURL(url);
}

export function EnterpriseTable<T extends object>({
  rowKey,
  data,
  serverTotal,
  columns,
  headerTitle,
  urlPrefix = '',
  filterFields = [],
  matchFilter,
  enableSelection = true,
  getCheckboxProps,
  primaryAction,
  onBatchDelete,
  batchActions = [],
  extraToolbarLeft,
  exportFileName,
  exportRow,
  onRefresh,
  scrollX = 'max-content',
  defaultPageSize = 20,
  footerNote,
}: EnterpriseTableProps<T>) {
  const { t } = useTranslation();
  const { message } = AntdApp.useApp();
  const [searchParams, setSearchParams] = useSearchParams();

  const paramKey = useCallback((k: string) => (urlPrefix ? `${urlPrefix}_${k}` : k), [urlPrefix]);

  const filterSignature = filterFields
    .map(
      (f) =>
        `${encodeURIComponent(f.name)}=${encodeURIComponent(searchParams.get(paramKey(f.name)) ?? '')}`,
    )
    .join('&');

  const committedFilters = useMemo(() => {
    const map: Record<string, string> = {};
    if (!filterSignature) return map;
    for (const pair of filterSignature.split('&')) {
      const eq = pair.indexOf('=');
      if (eq > 0) {
        map[decodeURIComponent(pair.slice(0, eq))] = decodeURIComponent(pair.slice(eq + 1));
      }
    }
    return map;
  }, [filterSignature]);

  const [draftFilters, setDraftFilters] = useState<Record<string, string>>(committedFilters);
  useEffect(() => {
    setDraftFilters(committedFilters);
  }, [committedFilters]);

  const { page, pageSize } = useUrlPaginationParams(defaultPageSize, urlPrefix);

  const [filterExpanded, setFilterExpanded] = useState(false);
  const [density, setDensity] = useState<TableDensity>('middle');
  const [refreshing, setRefreshing] = useState(false);
  const [selectedKeys, setSelectedKeys] = useState<Key[]>([]);
  const [hiddenColKeys, setHiddenColKeys] = useState<string[]>([]);
  const [batchDeleteOpen, setBatchDeleteOpen] = useState(false);

  const toggleableColumns = useMemo(
    () =>
      columns
        .map((col, idx) => ({
          colKey: String(col.key ?? ('dataIndex' in col ? col.dataIndex : idx)),
          title: typeof col.title === 'string' ? col.title : `#${idx + 1}`,
          fixedRight: col.fixed === 'right',
        }))
        .filter((c) => !c.fixedRight),
    [columns],
  );

  const visibleColumns = useMemo(
    () =>
      columns.filter((col, idx) => {
        const colKey = String(col.key ?? ('dataIndex' in col ? col.dataIndex : idx));
        return !hiddenColKeys.includes(colKey);
      }),
    [columns, hiddenColKeys],
  );

  const commitFiltersToUrl = useCallback(
    (nextFilters: Record<string, string>) => {
      const next = new URLSearchParams(searchParams);
      for (const f of filterFields) {
        const val = (nextFilters[f.name] ?? '').trim();
        if (val) {
          next.set(paramKey(f.name), val);
        } else {
          next.delete(paramKey(f.name));
        }
      }
      next.set(paramKey('page'), '1');
      setSearchParams(next);
    },
    [filterFields, paramKey, searchParams, setSearchParams],
  );

  const handleSearch = () => commitFiltersToUrl(draftFilters);

  const handleReset = () => {
    const empty: Record<string, string> = {};
    for (const f of filterFields) empty[f.name] = '';
    setDraftFilters(empty);
    commitFiltersToUrl(empty);
  };

  const handlePageChange = (nextPage: number, nextSize: number) => {
    const next = new URLSearchParams(searchParams);
    next.set(paramKey('page'), String(nextPage));
    next.set(paramKey('page_size'), String(Math.min(nextSize, 200)));
    setSearchParams(next);
  };

  const hasActiveFilter = useMemo(
    () => Object.values(committedFilters).some((v) => v.trim().length > 0),
    [committedFilters],
  );

  const filteredData = useMemo(() => {
    if (!matchFilter || !hasActiveFilter) return data;
    return data.filter((row) => matchFilter(row, committedFilters));
  }, [committedFilters, data, hasActiveFilter, matchFilter]);

  const isServerPaged = typeof serverTotal === 'number';

  const pagedData = useMemo(() => {
    if (isServerPaged) return filteredData;
    const start = (page - 1) * pageSize;
    return filteredData.slice(start, start + pageSize);
  }, [filteredData, isServerPaged, page, pageSize]);

  const effectiveTotal = isServerPaged && !hasActiveFilter ? serverTotal : filteredData.length;

  const dataMap = useMemo(() => {
    const map = new Map<string, T>();
    for (const item of filteredData) {
      map.set(String(item[rowKey]), item);
    }
    return map;
  }, [filteredData, rowKey]);

  const validSelectedKeys = useMemo(
    () => (enableSelection ? selectedKeys.map(String).filter((k) => dataMap.has(k)) : []),
    [dataMap, enableSelection, selectedKeys],
  );

  const selectedRows = useMemo(
    () => validSelectedKeys.map((k) => dataMap.get(k)).filter((r): r is T => Boolean(r)),
    [dataMap, validSelectedKeys],
  );

  const clearSelection = useCallback(() => setSelectedKeys([]), []);

  const handleRefresh = () => {
    setRefreshing(true);
    if (onRefresh) {
      void Promise.resolve(onRefresh()).finally(() => setRefreshing(false));
      return;
    }
    window.setTimeout(() => setRefreshing(false), 200);
  };

  const handleExport = () => {
    if (!exportFileName) return;
    const targetRows = selectedRows.length > 0 ? selectedRows : filteredData;
    if (targetRows.length === 0) return;
    const mapped = targetRows.map((row) => {
      if (exportRow) return exportRow(row);
      const plain: Record<string, string | number> = {};
      for (const [k, v] of Object.entries(row as Record<string, unknown>)) {
        if (typeof v === 'string') {
          plain[k] = normalizeIsoToBeijingIfMatch(v);
        } else if (typeof v === 'number' || typeof v === 'boolean') {
          plain[k] = String(v);
        }
      }
      return plain;
    });
    triggerCsvDownload(exportFileName, mapped);
    void message.success(t('common.actionSuccess'));
  };

  const displayedFilterFields =
    filterFields.length > 3 && !filterExpanded ? filterFields.slice(0, 3) : filterFields;

  return (
    <div>
      {filterFields.length > 0 && (
        <div className="pm-filter-card">
          <Flex wrap gap="12px 20px" align="center">
            {displayedFilterFields.map((field) => (
              <Flex key={field.name} align="center" gap={10}>
                <Typography.Text type="secondary" style={{ fontSize: 14, whiteSpace: 'nowrap' }}>
                  {field.label}
                </Typography.Text>
                {field.type === 'select' ? (
                  <Select
                    allowClear
                    value={draftFilters[field.name] || undefined}
                    placeholder={field.placeholder ?? t('common.all')}
                    style={{ width: field.width ?? 160 }}
                    options={field.options}
                    onChange={(val) => {
                      const nextVal = val ?? '';
                      const next = { ...draftFilters, [field.name]: nextVal };
                      setDraftFilters(next);
                      commitFiltersToUrl(next);
                    }}
                  />
                ) : (
                  <Input
                    allowClear
                    value={draftFilters[field.name] ?? ''}
                    placeholder={field.placeholder ?? field.label}
                    style={{ width: field.width ?? 200 }}
                    onChange={(e) =>
                      setDraftFilters((prev) => ({ ...prev, [field.name]: e.target.value }))
                    }
                    onPressEnter={handleSearch}
                  />
                )}
              </Flex>
            ))}

            <Space size={10}>
              <Button className="pm-ink-btn" icon={<SearchOutlined />} onClick={handleSearch}>
                {t('common.query')}
              </Button>
              <Button icon={<ReloadOutlined />} onClick={handleReset}>
                {t('common.reset')}
              </Button>
              {filterFields.length > 3 && (
                <Button
                  type="link"
                  icon={filterExpanded ? <UpOutlined /> : <DownOutlined />}
                  onClick={() => setFilterExpanded((v) => !v)}
                >
                  {filterExpanded ? t('common.collapse') : t('common.expand')}
                </Button>
              )}
            </Space>
          </Flex>
        </div>
      )}

      <div className="pm-table-card">
        <Flex align="center" justify="space-between" wrap gap={12} style={{ marginBottom: 16 }}>
          <Space wrap size={12}>
            {headerTitle && <h2 className="pm-block-title">{headerTitle}</h2>}
            {onBatchDelete && validSelectedKeys.length > 0 && (
              <Button
                danger
                icon={<DeleteOutlined />}
                onClick={() => setBatchDeleteOpen(true)}
              >
                {`${t('common.batchDelete')} (${validSelectedKeys.length})`}
              </Button>
            )}
            {validSelectedKeys.length > 0 &&
              batchActions.map((act) => (
                <Button
                  key={act.key}
                  danger={act.danger}
                  icon={act.icon}
                  onClick={() => {
                    void Promise.resolve(
                      act.onClick(validSelectedKeys, selectedRows, clearSelection),
                    ).catch((err) => {
                      void message.error(err instanceof Error ? err.message : '操作失败');
                    });
                  }}
                >
                  {`${act.label} (${validSelectedKeys.length})`}
                </Button>
              ))}
            {extraToolbarLeft}
          </Space>

          <Space wrap size={8}>
            {exportFileName && (
              <Button
                icon={<DownloadOutlined />}
                disabled={filteredData.length === 0}
                onClick={handleExport}
              >
                {validSelectedKeys.length > 0
                  ? `${t('common.exportSelected')} (${validSelectedKeys.length})`
                  : t('common.export')}
              </Button>
            )}
            {primaryAction && (
              <Button
                type="primary"
                icon={primaryAction.icon ?? <PlusOutlined />}
                onClick={primaryAction.onClick}
              >
                {primaryAction.label}
              </Button>
            )}
            <Tooltip title={t('common.refresh')}>
              <Button
                type="text"
                shape="circle"
                aria-label={t('common.refresh')}
                icon={<ReloadOutlined spin={refreshing} />}
                onClick={handleRefresh}
              />
            </Tooltip>

            <Dropdown
              trigger={['click']}
              placement="bottomRight"
              menu={{
                selectable: true,
                selectedKeys: [density],
                items: [
                  { key: 'large', label: t('common.densityLarge') },
                  { key: 'middle', label: t('common.densityMiddle') },
                  { key: 'small', label: t('common.densitySmall') },
                ],
                onClick: ({ key }) => setDensity(key as TableDensity),
              }}
            >
              <Tooltip title={t('common.density')}>
                <Button
                  type="text"
                  shape="circle"
                  aria-label={t('common.density')}
                  icon={<ColumnHeightOutlined />}
                />
              </Tooltip>
            </Dropdown>

            <Popover
              trigger="click"
              placement="bottomRight"
              title={
                <Flex align="center" justify="space-between" gap={16}>
                  <span>{t('common.columnSetting')}</span>
                  <Button type="link" size="small" style={{ padding: 0 }} onClick={() => setHiddenColKeys([])}>
                    {t('common.resetColumns')}
                  </Button>
                </Flex>
              }
              content={
                <Flex vertical gap={6} style={{ minWidth: 168 }}>
                  {toggleableColumns.map((col) => {
                    const checked = !hiddenColKeys.includes(col.colKey);
                    return (
                      <Checkbox
                        key={col.colKey}
                        checked={checked}
                        onChange={(e) => {
                          if (e.target.checked) {
                            setHiddenColKeys((prev) => prev.filter((k) => k !== col.colKey));
                          } else if (toggleableColumns.length - hiddenColKeys.length > 1) {
                            setHiddenColKeys((prev) => [...prev, col.colKey]);
                          }
                        }}
                      >
                        {col.title}
                      </Checkbox>
                    );
                  })}
                </Flex>
              }
            >
              <Tooltip title={t('common.columnSetting')}>
                <Button
                  type="text"
                  shape="circle"
                  aria-label={t('common.columnSetting')}
                  icon={<SettingOutlined />}
                />
              </Tooltip>
            </Popover>
          </Space>
        </Flex>

        {/* Multi-Select Batch Selection Strip */}
        {enableSelection && validSelectedKeys.length > 0 && (
          <div className="pm-selection-bar">
            <Space size={16}>
              <Typography.Text strong style={{ color: 'var(--ant-color-primary)', fontSize: 14 }}>
                {t('common.selectedCount', { count: validSelectedKeys.length })}
              </Typography.Text>
              {exportFileName && (
                <Button type="link" style={{ padding: 0 }} onClick={handleExport}>
                  {t('common.exportSelected')}
                </Button>
              )}
            </Space>
            <Button type="link" style={{ padding: 0 }} onClick={clearSelection}>
              {t('common.clearSelection')}
            </Button>
          </div>
        )}

        <Table<T>
          rowKey={rowKey}
          size={density}
          loading={refreshing}
          scroll={{ x: scrollX }}
          pagination={false}
          dataSource={pagedData}
          columns={visibleColumns}
          rowSelection={
            enableSelection
              ? {
                  columnWidth: 44,
                  fixed: 'left',
                  preserveSelectedRowKeys: true,
                  selectedRowKeys: validSelectedKeys,
                  onChange: (keys) => setSelectedKeys(keys),
                  getCheckboxProps,
                }
              : undefined
          }
          locale={{
            emptyText: (
              <Empty
                image={Empty.PRESENTED_IMAGE_SIMPLE}
                description={hasActiveFilter ? t('common.emptySearch') : t('common.emptyData')}
              >
                {hasActiveFilter ? (
                  <Button onClick={handleReset}>{t('common.reset')}</Button>
                ) : primaryAction ? (
                  <Button
                    type="primary"
                    icon={primaryAction.icon ?? <PlusOutlined />}
                    onClick={primaryAction.onClick}
                  >
                    {primaryAction.label}
                  </Button>
                ) : null}
              </Empty>
            ),
          }}
        />

        {/* Always-Visible Enterprise Pagination Footer */}
        <Flex
          align="center"
          justify={footerNote ? 'space-between' : 'flex-end'}
          wrap
          gap={12}
          style={{
            marginTop: 16,
            paddingTop: 16,
            borderTop: '1px solid var(--ant-color-border-secondary)',
          }}
        >
          {footerNote && (
            <Typography.Text type="secondary" style={{ fontSize: 13 }}>
              {footerNote}
            </Typography.Text>
          )}
          <Pagination
            current={page}
            pageSize={pageSize}
            total={effectiveTotal}
            showSizeChanger
            showQuickJumper
            pageSizeOptions={[10, 20, 50, 100, 200]}
            showTotal={(total) => t('common.totalRecords', { total })}
            onChange={handlePageChange}
          />
        </Flex>
      </div>

      {onBatchDelete && (
        <Modal
          centered
          width={400}
          open={batchDeleteOpen}
          title={t('common.deleteConfirmTitle')}
          okText={t('common.delete')}
          okButtonProps={{ danger: true }}
          cancelText={t('common.cancel')}
          onCancel={() => setBatchDeleteOpen(false)}
          onOk={async () => {
            try {
              await onBatchDelete(validSelectedKeys, selectedRows);
              clearSelection();
              setBatchDeleteOpen(false);
            } catch (err) {
              void message.error(err instanceof Error ? err.message : '删除失败');
              throw err;
            }
          }}
        >
          <Typography.Text type="secondary">
            {`${t('common.selectedCount', { count: validSelectedKeys.length })} · ${t('common.deleteConfirmDesc')}`}
          </Typography.Text>
        </Modal>
      )}
    </div>
  );
}
