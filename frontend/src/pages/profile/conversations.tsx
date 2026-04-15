import { DeleteOutlined, EditOutlined, LinkOutlined, ReloadOutlined } from '@ant-design/icons';
import { Button, Drawer, Empty, Input, Modal, Pagination, Popconfirm, Select, Space, Spin, Tag } from 'antd';
import { useEffect, useMemo, useState } from 'react';
import {
  deleteConversation,
  generateConversationSummary,
  getConversationDetail,
  listConversations,
  listUserInterfaces,
  updateConversation,
  type ConversationDetailResp,
  type ConversationItem,
  type UserInterfaceItem
} from '@/api/endpoints/user-interface';
import { notifyApiError } from '@/lib/api-error';
import { useI18n } from '@/i18n';
import { notifySuccess, notifyWarning } from '@/lib/notify';
import { ProfileShell } from './common';

function formatDateTime(value?: string): string {
  if (!value) return '-';
  const parsed = new Date(value);
  if (Number.isNaN(parsed.getTime())) return value;
  return parsed.toLocaleString();
}

function getStatusColor(statusCode: number): string {
  if (statusCode >= 500) return 'red';
  if (statusCode >= 400) return 'orange';
  if (statusCode >= 300) return 'blue';
  return 'green';
}

function getRoleColor(role: string): string {
  switch (role) {
    case 'assistant':
      return 'cyan';
    case 'system':
      return 'purple';
    case 'tool':
      return 'gold';
    default:
      return 'blue';
  }
}

export default function ProfileConversationsPage() {
  const { t } = useI18n();
  const [loading, setLoading] = useState(false);
  const [detailLoading, setDetailLoading] = useState(false);
  const [items, setItems] = useState<ConversationItem[]>([]);
  const [sourceClients, setSourceClients] = useState<string[]>([]);
  const [interfaces, setInterfaces] = useState<UserInterfaceItem[]>([]);
  const [total, setTotal] = useState(0);
  const [searchKeyword, setSearchKeyword] = useState('');
  const [selectedInterfaceId, setSelectedInterfaceId] = useState<number>();
  const [selectedClient, setSelectedClient] = useState<string>();
  const [selectedContextType, setSelectedContextType] = useState<string>();
  const [selectedHasSummary, setSelectedHasSummary] = useState<string>();
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [detailOpen, setDetailOpen] = useState(false);
  const [detail, setDetail] = useState<ConversationDetailResp | null>(null);
  const [renameOpen, setRenameOpen] = useState(false);
  const [renameValue, setRenameValue] = useState('');
  const [editingConversation, setEditingConversation] = useState<ConversationItem | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [selectedRequestId, setSelectedRequestId] = useState<number | null>(null);
  const [expandedMessageIds, setExpandedMessageIds] = useState<number[]>([]);

  const interfaceOptions = useMemo(() => interfaces.map((item) => ({ value: item.id, label: item.name })), [interfaces]);
  const interfaceNameMap = useMemo(() => new Map(interfaces.map((item) => [item.id, item.name])), [interfaces]);
  const clientOptions = useMemo(() => sourceClients.map((value) => ({ value, label: value })), [sourceClients]);
  const contextOptions = useMemo(
    () => [
      { value: 'general', label: t('profile.conversationContextGeneral') },
      { value: 'project', label: t('profile.conversationContextProject') }
    ],
    [t]
  );
  const summaryOptions = useMemo(
    () => [
      { value: 'true', label: t('profile.conversationSummaryWith') },
      { value: 'false', label: t('profile.conversationSummaryWithout') }
    ],
    [t]
  );

  const loadConversations = async (
    nextPage = page,
    nextPageSize = pageSize,
    nextKeyword = searchKeyword,
    nextInterfaceId = selectedInterfaceId,
    nextClient = selectedClient,
    nextContextType = selectedContextType,
    nextHasSummary = selectedHasSummary
  ) => {
    setLoading(true);
    try {
      const response = await listConversations({
        keyword: nextKeyword.trim() || undefined,
        interface_id: nextInterfaceId,
        source_client: nextClient,
        context_type: nextContextType,
        has_summary: nextHasSummary === 'true' ? true : nextHasSummary === 'false' ? false : undefined,
        page: nextPage,
        page_size: nextPageSize
      });
      setItems(response.list);
      setSourceClients(response.source_clients);
      setTotal(response.total);
      setPage(response.page);
      setPageSize(response.page_size);
    } catch (error) {
      notifyApiError(error, t('profile.conversationsLoadFailed'));
    } finally {
      setLoading(false);
    }
  };

  const loadDetail = async (id: number) => {
    setDetailLoading(true);
    setDetailOpen(true);
    try {
      const response = await getConversationDetail(id);
      setDetail(response);
      setSelectedRequestId(null);
      setExpandedMessageIds([]);
    } catch (error) {
      notifyApiError(error, t('profile.conversationDetailLoadFailed'));
      setDetailOpen(false);
    } finally {
      setDetailLoading(false);
    }
  };

  const syncConversationItem = (nextItem: ConversationItem) => {
    setItems((prev) => prev.map((item) => (item.id === nextItem.id ? nextItem : item)));
    setDetail((prev) =>
      prev && prev.conversation.id === nextItem.id
        ? {
            ...prev,
            conversation: nextItem
          }
        : prev
    );
  };

  const openRenameModal = (item: ConversationItem) => {
    setEditingConversation(item);
    setRenameValue(item.title || '');
    setRenameOpen(true);
  };

  const handleRename = async () => {
    if (!editingConversation) return;
    if (!renameValue.trim()) {
      notifyWarning(t('profile.conversationRenameRequired'));
      return;
    }

    setSubmitting(true);
    try {
      const updated = await updateConversation(editingConversation.id, { title: renameValue.trim() });
      syncConversationItem(updated);
      notifySuccess(t('profile.conversationRenamed'));
      setRenameOpen(false);
    } catch (error) {
      notifyApiError(error, t('profile.conversationRenameFailed'));
    } finally {
      setSubmitting(false);
    }
  };

  const handleDelete = async (item: ConversationItem) => {
    try {
      await deleteConversation(item.id);
      setItems((prev) => prev.filter((current) => current.id !== item.id));
      setTotal((prev) => Math.max(0, prev - 1));
      if (detail?.conversation.id === item.id) {
        setDetailOpen(false);
        setDetail(null);
      }
      notifySuccess(t('profile.conversationDeleted'));
    } catch (error) {
      notifyApiError(error, t('profile.conversationDeleteFailed'));
    }
  };

  const handleGenerateSummary = async (item: ConversationItem) => {
    try {
      const updated = await generateConversationSummary(item.id);
      syncConversationItem(updated);
      notifySuccess(t('profile.conversationSummaryGenerated'));
      if (detail?.conversation.id === item.id) {
        await loadDetail(item.id);
      }
    } catch (error) {
      notifyApiError(error, t('profile.conversationSummaryFailed'));
    }
  };

  const toggleMessageExpanded = (messageID: number) => {
    setExpandedMessageIds((prev) => (prev.includes(messageID) ? prev.filter((id) => id !== messageID) : [...prev, messageID]));
  };

  const isMessageExpanded = (messageID: number) => expandedMessageIds.includes(messageID);

  const truncateMessageContent = (content: string, expanded: boolean): string => {
    if (expanded || content.length <= 260) {
      return content;
    }
    return `${content.slice(0, 260)}...`;
  };

  useEffect(() => {
    const bootstrap = async () => {
      try {
        const interfaceList = await listUserInterfaces();
        setInterfaces(interfaceList);
      } catch (error) {
        notifyApiError(error, t('profile.conversationsLoadFailed'));
      }
      await loadConversations(1, 20, '', undefined);
    };
    void bootstrap();
  }, [t]);

  return (
    <ProfileShell activeKey="conversations">
      <div className="space-y-5">
        <section className="rounded-[28px] border border-slate-200 bg-white/90 px-6 py-7 shadow-[0_12px_40px_rgba(15,23,42,0.04)]">
          <div className="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
            <div>
              <h2 className="text-[20px] font-semibold tracking-tight text-slate-900">{t('profile.conversationsTitle')}</h2>
              <p className="mt-3 text-[15px] leading-7 text-slate-500">{t('profile.conversationsDesc')}</p>
            </div>
            <Space wrap>
              <Input
                allowClear
                className="ant-surface-input min-w-[220px] sm:min-w-[280px]"
                placeholder={t('profile.conversationsSearchPlaceholder')}
                value={searchKeyword}
                onChange={(event) => setSearchKeyword(event.target.value)}
                onPressEnter={() => void loadConversations(1, pageSize)}
              />
              <Select
                allowClear
                className="ant-surface-select min-w-[180px]"
                options={interfaceOptions}
                placeholder={t('profile.conversationsInterfacePlaceholder')}
                value={selectedInterfaceId}
                onChange={(value) => setSelectedInterfaceId(value)}
              />
              <Select
                allowClear
                className="ant-surface-select min-w-[180px]"
                options={clientOptions}
                placeholder={t('profile.conversationsClientPlaceholder')}
                value={selectedClient}
                onChange={(value) => setSelectedClient(value)}
              />
              <Select
                allowClear
                className="ant-surface-select min-w-[180px]"
                options={contextOptions}
                placeholder={t('profile.conversationsContextPlaceholder')}
                value={selectedContextType}
                onChange={(value) => setSelectedContextType(value)}
              />
              <Select
                allowClear
                className="ant-surface-select min-w-[180px]"
                options={summaryOptions}
                placeholder={t('profile.conversationsSummaryPlaceholder')}
                value={selectedHasSummary}
                onChange={(value) => setSelectedHasSummary(value)}
              />
              <Button className="ant-surface-btn-primary !h-11" onClick={() => void loadConversations(1, pageSize)} type="primary">
                {t('admin.searchButton')}
              </Button>
              <Button className="ant-surface-btn-outline !h-11" icon={<ReloadOutlined />} onClick={() => void loadConversations(page, pageSize)}>
                {t('profile.conversationsRefresh')}
              </Button>
              <Button
                className="ant-surface-btn-outline !h-11"
                onClick={() => {
                  setSearchKeyword('');
                  setSelectedInterfaceId(undefined);
                  setSelectedClient(undefined);
                  setSelectedContextType(undefined);
                  setSelectedHasSummary(undefined);
                  void loadConversations(1, pageSize, '', undefined, undefined, undefined, undefined);
                }}
              >
                {t('admin.resetButton')}
              </Button>
            </Space>
          </div>
        </section>

        <section className="rounded-[28px] border border-slate-200 bg-white/90 px-6 py-7 shadow-[0_12px_40px_rgba(15,23,42,0.04)]">
          <div className="mb-5 flex items-center justify-between gap-3">
            <p className="text-sm text-slate-500">{`${t('profile.conversationsTotal')}: ${total}`}</p>
            <Pagination
              current={page}
              pageSize={pageSize}
              total={total}
              showSizeChanger
              pageSizeOptions={['10', '20', '50', '100']}
              onChange={(nextPage, nextPageSize) => void loadConversations(nextPage, nextPageSize)}
            />
          </div>

          {loading ? (
            <div className="flex min-h-[280px] items-center justify-center">
              <Spin size="large" />
            </div>
          ) : items.length === 0 ? (
            <div className="flex min-h-[280px] items-center justify-center">
              <Empty />
            </div>
          ) : (
            <div className="space-y-4">
              {items.map((item) => (
                <article
                  key={item.id}
                  className="rounded-[24px] border border-slate-200 bg-white px-5 py-5 shadow-[0_8px_26px_rgba(15,23,42,0.03)]"
                >
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <h3 className="text-[17px] font-semibold text-slate-900">{item.title || 'Untitled Conversation'}</h3>
                        <Tag color="blue">{item.source_protocol}</Tag>
                        {item.source_client ? <Tag>{item.source_client}</Tag> : null}
                        <Tag color={item.context_type === 'project' ? 'geekblue' : 'default'}>
                          {item.project_name || (item.context_type === 'project' ? t('profile.conversationContextProject') : t('profile.conversationNoProject'))}
                        </Tag>
                        {item.summary ? <Tag color="green">{t('profile.conversationSummaryWith')}</Tag> : null}
                      </div>
                      <p className="mt-3 line-clamp-2 text-[14px] leading-7 text-slate-500">
                        {item.summary || item.last_message_preview || '-'}
                      </p>
                      <div className="mt-4 flex flex-wrap items-center gap-3 text-xs text-slate-400">
                        <span>{interfaceNameMap.get(item.user_interface_id) || `#${item.user_interface_id}`}</span>
                        <span>{`${item.message_count} messages`}</span>
                        <span>{`${item.request_count} requests`}</span>
                        <span>{formatDateTime(item.last_message_at)}</span>
                      </div>
                    </div>
                    <Button className="ant-surface-btn-outline" onClick={() => void loadDetail(item.id)}>
                      {t('profile.conversationOpenDetail')}
                    </Button>
                    <Button icon={<EditOutlined />} onClick={() => openRenameModal(item)} type="text">
                      {t('profile.conversationRename')}
                    </Button>
                    <Button onClick={() => void handleGenerateSummary(item)} type="text">
                      {t('profile.conversationGenerateSummary')}
                    </Button>
                    <Popconfirm title={t('profile.conversationDeleteConfirm')} onConfirm={() => void handleDelete(item)}>
                      <Button danger icon={<DeleteOutlined />} type="text">
                        {t('profile.conversationDelete')}
                      </Button>
                    </Popconfirm>
                  </div>
                </article>
              ))}
            </div>
          )}
        </section>

        <Drawer
          title={detail?.conversation?.title || t('profile.conversationDetailTitle')}
          open={detailOpen}
          onClose={() => setDetailOpen(false)}
          width={720}
        >
          {detailLoading || !detail ? (
            <div className="flex min-h-[320px] items-center justify-center">
              <Spin size="large" />
            </div>
          ) : (
            <div className="space-y-6">
              <section>
                <div className="flex flex-wrap items-center gap-2">
                  <Tag color="blue">{detail.conversation.source_protocol}</Tag>
                  {detail.conversation.source_client ? <Tag>{detail.conversation.source_client}</Tag> : null}
                  <Tag>{detail.conversation.context_type}</Tag>
                  {detail.conversation.project_name ? <Tag color="geekblue">{detail.conversation.project_name}</Tag> : null}
                  <Button icon={<EditOutlined />} onClick={() => openRenameModal(detail.conversation)} size="small" type="text">
                    {t('profile.conversationRename')}
                  </Button>
                  <Button onClick={() => void handleGenerateSummary(detail.conversation)} size="small" type="text">
                    {t('profile.conversationGenerateSummary')}
                  </Button>
                </div>
                {detail.conversation.summary ? <p className="mt-3 text-sm leading-7 text-slate-600">{detail.conversation.summary}</p> : null}
                {detail.conversation.workspace_path ? (
                  <p className="mt-3 break-all font-mono text-xs text-slate-500">{detail.conversation.workspace_path}</p>
                ) : null}
              </section>

              <section>
                <h4 className="mb-3 text-sm font-semibold text-slate-900">{t('profile.conversationMessages')}</h4>
                <div className="space-y-3">
                  {detail.messages.map((message) => (
                    <div
                      key={message.id}
                      className={`rounded-2xl border px-4 py-4 ${
                        selectedRequestId && message.gateway_request_id === selectedRequestId
                          ? 'border-sky-400 bg-sky-50 shadow-[0_0_0_1px_rgba(56,189,248,0.25)]'
                          : 'border-slate-200'
                      }`}
                    >
                      <div className="mb-2 flex flex-wrap items-center gap-2">
                        <Tag color={getRoleColor(message.role)}>{message.role}</Tag>
                        <Tag>{message.source}</Tag>
                        {message.gateway_request_id ? (
                          <Button
                            icon={<LinkOutlined />}
                            onClick={() => setSelectedRequestId(message.gateway_request_id ?? null)}
                            size="small"
                            type="text"
                          >
                            {`${t('profile.conversationLinkedRequest')} #${message.gateway_request_id}`}
                          </Button>
                        ) : null}
                        <span className="text-xs text-slate-400">{formatDateTime(message.created_at)}</span>
                      </div>
                      <p className="whitespace-pre-wrap break-words text-[14px] leading-7 text-slate-700">
                        {truncateMessageContent(message.content || '-', isMessageExpanded(message.id))}
                      </p>
                      {(message.content || '').length > 260 ? (
                        <Button onClick={() => toggleMessageExpanded(message.id)} size="small" type="link">
                          {isMessageExpanded(message.id) ? t('profile.conversationShowLess') : t('profile.conversationShowMore')}
                        </Button>
                      ) : null}
                    </div>
                  ))}
                </div>
              </section>

              <section>
                <div className="mb-3 flex items-center justify-between gap-3">
                  <h4 className="text-sm font-semibold text-slate-900">{t('profile.conversationRequests')}</h4>
                  {selectedRequestId ? (
                    <Button onClick={() => setSelectedRequestId(null)} size="small" type="link">
                      {t('profile.conversationClearLink')}
                    </Button>
                  ) : null}
                </div>
                <div className="space-y-3">
                  {detail.requests.map((request) => (
                    <div
                      key={request.id}
                      className={`cursor-pointer rounded-2xl border px-4 py-4 ${
                        selectedRequestId === request.id
                          ? 'border-sky-400 bg-sky-50 shadow-[0_0_0_1px_rgba(56,189,248,0.25)]'
                          : 'border-slate-200 bg-slate-50'
                      }`}
                      onClick={() => setSelectedRequestId(request.id)}
                    >
                      <div className="flex flex-wrap items-center gap-2">
                        <Tag color="blue">#{request.id}</Tag>
                        <Tag color={getStatusColor(request.status_code)}>{request.status_code}</Tag>
                        <Tag>{request.model || '-'}</Tag>
                        <Tag>{request.request_path}</Tag>
                        {request.stream ? <Tag color="cyan">stream</Tag> : null}
                        <span className="text-xs text-slate-500">{`${request.latency_ms} ms`}</span>
                        <span className="text-xs text-slate-400">{formatDateTime(request.created_at)}</span>
                      </div>
                    </div>
                  ))}
                </div>
              </section>
            </div>
          )}
        </Drawer>

        <Modal
          open={renameOpen}
          onCancel={() => setRenameOpen(false)}
          onOk={() => void handleRename()}
          title={t('profile.conversationRenameTitle')}
          confirmLoading={submitting}
        >
          <Input
            className="ant-surface-input"
            placeholder={t('profile.conversationRenamePlaceholder')}
            value={renameValue}
            onChange={(event) => setRenameValue(event.target.value)}
            onPressEnter={() => void handleRename()}
          />
        </Modal>
      </div>
    </ProfileShell>
  );
}
