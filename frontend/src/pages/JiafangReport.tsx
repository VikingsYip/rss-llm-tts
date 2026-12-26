import React, { useState, useEffect, useRef } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  Card, Table, Button, Space, Tag, Modal, message, Typography, Select,
  Divider, Statistic, Row, Col, Empty, Tooltip, Alert,
} from 'antd';
import {
  ReloadOutlined, BulbOutlined, HistoryOutlined, ThunderboltOutlined,
  CheckCircleOutlined, CloseCircleOutlined, LinkOutlined, SendOutlined,
} from '@ant-design/icons';

const { Title, Text } = Typography;

// ===== 类型定义 =====
interface NewsItem {
  id: number;
  title: string;
  link?: string;
  sourceName?: string;
  publishedAt?: string;
  summary?: string;
  isFavorite?: boolean;
}

interface CandidateEntry {
  news: NewsItem;
  pushed: boolean;
  pushMediaId?: string;
}

interface TopicItem {
  index: number;
  newsId: number;
  sourceTitle: string;
  source: string;
  url: string;
  suitable: boolean;
  reason: string;
  summary: string;
  angle: string;
  candidateTitles: string[];
  priority: string; // S+ / S / A+ / A / B
  form: string;     // 公众号长文 / 单人口播 / 对话稿
}

interface JiafangReportRow {
  id: number;
  date: string;
  hours: number;
  newsCount: number;
  itemsCount: number;
  status: string;
  content: string;
  errorMessage?: string;
  createdAt: string;
}

interface PublishResult {
  index: number;
  title: string;
  priority: string;
  form: string;
  media_id?: string;
  dialogue_id?: number;
  error?: string;
}

// 优先级颜色
const priorityColor: Record<string, string> = {
  'S+': 'red',
  'S': 'red',
  'A+': 'green',
  'A': 'gold',
  'B': 'default',
};

const formOptions = [
  { value: '', label: '按报告判断' },
  { value: '公众号长文', label: '公众号长文' },
  { value: '单人口播', label: '单人口播（叶总）' },
  { value: '对话稿', label: '评论对话稿' },
];

// 后端响应通用结构（兼容 snake_case 与 camelCase）
interface ApiResp<T> {
  success: boolean;
  error?: string;
  [key: string]: unknown;
}

const JiafangReport: React.FC = () => {
  const [loading, setLoading] = useState(false);
  const [publishing, setPublishing] = useState(false);
  const [hours, setHours] = useState(24);
  const [candidates, setCandidates] = useState<CandidateEntry[]>([]);
  const [reports, setReports] = useState<JiafangReportRow[]>([]);
  const [activeReport, setActiveReport] = useState<JiafangReportRow | null>(null);
  const [items, setItems] = useState<TopicItem[]>([]);
  const navigate = useNavigate();
  const reportCardRef = useRef<HTMLDivElement>(null);
  const manualCardRef = useRef<HTMLDivElement>(null);
  const [manualReportId, setManualReportId] = useState<number | null>(null);
  const [manualIndex, setManualIndex] = useState<number | null>(null);
  const [manualForm, setManualForm] = useState<string>('');
  const [manualResult, setManualResult] = useState<{ ok: boolean; text: string } | null>(null);

  const scrollToReport = () => {
    requestAnimationFrame(() => {
      reportCardRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' });
    });
  };

  const scrollToManual = () => {
    if (!manualReportId && reports.length > 0) {
      syncManualSelection(activeReport || reports[0]);
    }
    requestAnimationFrame(() => {
      manualCardRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' });
    });
  };

  // 候选文章（选题窗口内：已收藏、未忽略、未推送过）
  const fetchCandidates = async () => {
    setLoading(true);
    try {
      const res = await fetch(`/api/jiafang/candidates?hours=${hours}`);
      const data = (await res.json()) as ApiResp<{ news?: CandidateEntry[] }>;
      if (data.success) {
        setCandidates((data.news as CandidateEntry[]) || []);
      } else {
        message.error(data.error || '获取候选文章失败');
      }
    } catch (e) {
      console.error(e);
      message.error('获取候选文章失败');
    } finally {
      setLoading(false);
    }
  };

  // 历史报告列表
  const fetchReports = async () => {
    try {
      const res = await fetch('/api/jiafang/reports?limit=20');
      const data = (await res.json()) as ApiResp<{ reports?: JiafangReportRow[] }>;
      if (data.success) {
        setReports((data.reports as JiafangReportRow[]) || []);
      }
    } catch (e) {
      console.error(e);
    }
  };

  // 打开一份报告，解析条目（兼容旧数据里的 sourceTitle / title 两种字段）
  const parseReportContent = (raw?: string): TopicItem[] => {
    try {
      const parsed = JSON.parse(raw || '[]');
      return Array.isArray(parsed) ? parsed : [];
    } catch (e) {
      console.error('报告内容解析失败', e);
      return [];
    }
  };

  const syncManualSelection = (report: JiafangReportRow | null) => {
    if (!report) return;
    const parsed = parseReportContent(report.content);
    const firstSuitable = parsed.find((i) => i.suitable);
    setManualReportId(report.id);
    setManualIndex(firstSuitable ? firstSuitable.index : null);
    setManualForm(firstSuitable?.form || '');
    setManualResult(null);
  };

  const openReport = (report: JiafangReportRow) => {
    setActiveReport(report);
    setItems(parseReportContent(report.content));
    syncManualSelection(report);
    message.info(`已打开报告 #${report.id}（${report.date}）`);
    scrollToReport();
  };

  // 生成当日选题报告（按近 hours 小时的收藏文章）
  const handleGenerate = async () => {
    setLoading(true);
    try {
      const res = await fetch('/api/jiafang/report', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ hours }),
      });
      const data = (await res.json()) as ApiResp<{ report?: JiafangReportRow }>;
      if (data.success) {
        message.success('选题报告已生成');
        const report = (data.report as JiafangReportRow) || null;
        setActiveReport(report);
        setItems(parseReportContent(report?.content));
        syncManualSelection(report);
        scrollToReport();
        fetchReports();
        fetchCandidates();
      } else {
        message.error(data.error || '生成选题报告失败');
      }
    } catch (e) {
      console.error(e);
      message.error('生成选题报告失败');
    } finally {
      setLoading(false);
    }
  };

  // 一键运行：生成报告 + 按优先级自动推送成稿到公众号草稿箱
  const handleRunDaily = async (minPriority: string) => {
    setLoading(true);
    try {
      const res = await fetch('/api/jiafang/run-daily', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ hours, autoPublish: true, minPriority }),
      });
      const data = (await res.json()) as ApiResp<{ report?: JiafangReportRow; published?: PublishResult[] }>;
      if (data.success) {
        const report = (data.report as JiafangReportRow) || null;
        setActiveReport(report);
        setItems(parseReportContent(report?.content));
        const published = (data.published as PublishResult[]) || [];
        const ok = published.filter((p) => !p.error);
        const failed = published.filter((p) => p.error);
        if (ok.length > 0) {
          message.success(`已自动推送 ${ok.length} 篇成稿到公众号草稿箱`);
        }
        if (failed.length > 0) {
          message.warning(`${failed.length} 篇推送失败：${failed.map((f) => `${f.title}（${f.error}）`).join('；')}`);
        }
        if (published.length === 0) {
          message.info(`本报告没有达到 ${minPriority} 优先级的条目，未推送成稿`);
        }
        fetchReports();
        fetchCandidates();
      } else {
        message.error(data.error || '一键运行失败');
      }
    } catch (e) {
      console.error(e);
      message.error('一键运行失败');
    } finally {
      setLoading(false);
    }
  };

  // 手工推送：按所选报告、条目与形态生成成稿并推送到公众号草稿箱
  const handleManualPublish = () => {
    if (!manualReportId || manualIndex === null) {
      message.warning('请先选择报告和条目');
      return;
    }
    const selectedItem = manualItems.find((i) => i.index === manualIndex);
    Modal.confirm({
      title: '确认手工推送',
      content: `将报告 #${manualReportId} 第 ${manualIndex} 条「${selectedItem?.sourceTitle || ''}」按「${manualForm || selectedItem?.form || '报告判断'}」成稿并推送到公众号草稿箱？生成成稿约需 2~5 分钟，请耐心等待。`,
      okText: '确认推送',
      cancelText: '取消',
      onOk: async () => {
        setPublishing(true);
        setManualResult(null);
        try {
          const res = await fetch('/api/jiafang/publish', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ reportId: manualReportId, index: manualIndex, form: manualForm }),
          });
          const data = (await res.json()) as ApiResp<{ mediaId?: string }>;
          if (data.success) {
            const text = `推送成功，草稿 media_id: ${data.mediaId}`;
            setManualResult({ ok: true, text });
            message.success(text);
            fetchReports();
            fetchCandidates();
          } else {
            const text = data.error || '推送失败';
            setManualResult({ ok: false, text });
            message.error(text);
          }
        } catch (e) {
          console.error(e);
          const text = '推送失败：网络或请求异常';
          setManualResult({ ok: false, text });
          message.error(text);
        } finally {
          setPublishing(false);
        }
      },
    });
  };

  useEffect(() => {
    fetchCandidates();
    fetchReports();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // 默认选中当前查看的报告或最新一份报告，便于直接使用手工推送
  useEffect(() => {
    if (manualReportId === null && reports.length > 0) {
      syncManualSelection(reports.find((r) => r.id === activeReport?.id) || reports[0]);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [reports, activeReport, manualReportId]);

  const manualReport = reports.find((r) => r.id === manualReportId)
    || (activeReport?.id === manualReportId ? activeReport : null);
  const manualItems = manualReport
    ? parseReportContent(manualReport.content).filter((i) => i.suitable)
    : [];

  const suitableCount = items.filter((i) => i.suitable).length;
  const unsuitableCount = items.filter((i) => !i.suitable).length;

  const candidateColumns = [
    {
      title: '标题',
      key: 'title',
      ellipsis: true,
      render: (_: unknown, r: CandidateEntry) => (
        <Space>
          <span>{r.news?.title}</span>
          {r.news?.link && (
            <Tooltip title="打开原文">
              <a href={r.news.link} target="_blank" rel="noreferrer"><LinkOutlined /></a>
            </Tooltip>
          )}
        </Space>
      ),
    },
    { title: '来源', key: 'source', width: 120, ellipsis: true, render: (_: unknown, r: CandidateEntry) => r.news?.sourceName || '-' },
    {
      title: '发布时间',
      key: 'publishedAt',
      width: 160,
      render: (_: unknown, r: CandidateEntry) => (r.news?.publishedAt ? new Date(r.news.publishedAt).toLocaleString() : '-'),
    },
    {
      title: '状态',
      key: 'status',
      width: 100,
      render: (_: unknown, r: CandidateEntry) => (r.pushed ? <Tag color="success">已推送</Tag> : <Tag color="warning">待选</Tag>),
    },
  ];

  const reportColumns = [
    { title: '日期', dataIndex: 'date', key: 'date', width: 110 },
    { title: '窗口(小时)', dataIndex: 'hours', key: 'hours', width: 90 },
    { title: '候选数', dataIndex: 'newsCount', key: 'newsCount', width: 80 },
    { title: '条目数', dataIndex: 'itemsCount', key: 'itemsCount', width: 80 },
    {
      title: '生成时间',
      dataIndex: 'createdAt',
      key: 'createdAt',
      width: 160,
      render: (v: string) => (v ? new Date(v).toLocaleString() : '-'),
    },
    {
      title: '操作',
      key: 'actions',
      width: 160,
      render: (_: unknown, record: JiafangReportRow) => (
        <Space size={0}>
          <Button type="link" icon={<HistoryOutlined />} onClick={() => openReport(record)}>
            查看
          </Button>
          <Button
            type="link"
            icon={<SendOutlined />}
            onClick={() => {
              setActiveReport(record);
              setItems(parseReportContent(record.content));
              syncManualSelection(record);
              scrollToManual();
            }}
          >
            推送
          </Button>
        </Space>
      ),
    },
  ];

  const itemColumns = [
    { title: '#', dataIndex: 'index', key: 'index', width: 40 },
    { title: '标题', dataIndex: 'sourceTitle', key: 'sourceTitle', ellipsis: true },
    {
      title: '优先级',
      dataIndex: 'priority',
      key: 'priority',
      width: 80,
      render: (p: string) => (p ? <Tag color={priorityColor[p] || 'default'}>{p}</Tag> : '-'),
    },
    {
      title: '形态',
      dataIndex: 'form',
      key: 'form',
      width: 110,
      render: (f: string) => (f ? <Tag>{f}</Tag> : '-'),
    },
    {
      title: '甲方角度',
      dataIndex: 'angle',
      key: 'angle',
      ellipsis: true,
      render: (a: string) => (a ? <Text type="secondary">{a}</Text> : '-'),
    },
    {
      title: '候选标题',
      dataIndex: 'candidateTitles',
      key: 'candidateTitles',
      width: 200,
      render: (titles: string[]) => (
        titles && titles.length ? (
          <div>{titles.map((t, i) => <div key={i} style={{ fontSize: 12 }}>{i + 1}. {t}</div>)}</div>
        ) : '-'
      ),
    },
    {
      title: '判断',
      key: 'suitable',
      width: 80,
      render: (_: unknown, item: TopicItem) => (item.suitable
        ? <Tag color="success" icon={<CheckCircleOutlined />}>适合</Tag>
        : <Tag color="error" icon={<CloseCircleOutlined />}>排除</Tag>),
    },
  ];

  return (
    <div style={{ padding: '24px' }}>
      {/* 顶部操作栏 */}
      <Card style={{ marginBottom: 16 }}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 12 }}>
          <Title level={2} style={{ margin: 0 }}>
            <BulbOutlined style={{ color: '#c9a84c', marginRight: 8 }} />
            甲方视觉 · 当天选题报告
          </Title>
          <Space>
            <Select
              value={hours}
              onChange={(v: number) => setHours(v)}
              style={{ width: 140 }}
              options={[
                { value: 12, label: '近12小时' },
                { value: 24, label: '近24小时' },
                { value: 48, label: '近48小时' },
                { value: 72, label: '近72小时' },
              ]}
            />
            <Button type="primary" icon={<BulbOutlined />} loading={loading} onClick={handleGenerate}>
              生成选题报告
            </Button>
            <Button icon={<ThunderboltOutlined />} loading={loading} onClick={() => handleRunDaily('A+')}>
              一键生成+推送
            </Button>
            <Button icon={<SendOutlined />} loading={publishing} onClick={scrollToManual}>
              手工推送
            </Button>
            <Button icon={<ReloadOutlined />} loading={loading} onClick={fetchCandidates}>
              刷新
            </Button>
          </Space>
        </div>
        <Text type="secondary" style={{ display: 'block', marginTop: 8 }}>
          从近 {hours} 小时内「已收藏、未忽略、未推送过」的文章中，按甲方视觉内容标准自动筛选，生成每日选题报告；可通过「手工推送」选择任意历史报告的条目逐条成稿推送，或用「一键生成+推送」按优先级（A+ 及以上）自动发布。
        </Text>
      </Card>

      {/* 当前报告统计 */}
      {activeReport && (
        <div ref={reportCardRef}>
        <Card
          title={`当前报告 #${activeReport.id} · ${activeReport.date}${activeReport.createdAt ? ' · ' + new Date(activeReport.createdAt).toLocaleString() : ''}`}
          style={{ marginBottom: 16 }}
        >
          <Row gutter={16}>
            <Col span={6}><Statistic title="报告日期" value={activeReport.date} /></Col>
            <Col span={6}><Statistic title="候选文章" value={activeReport.newsCount} /></Col>
            <Col span={6}><Statistic title="适合条目" value={suitableCount} valueStyle={{ color: '#27ae60' }} /></Col>
            <Col span={6}><Statistic title="排除条目" value={unsuitableCount} valueStyle={{ color: '#e74c3c' }} /></Col>
          </Row>
          <Divider />
          <Table
            columns={itemColumns}
            dataSource={items}
            rowKey="index"
            pagination={false}
            size="small"
            scroll={{ x: 900 }}
          />
        </Card>
        </div>
      )}

      {/* 手工推送成稿 */}
      <div ref={manualCardRef}>
        <Card title="手工推送成稿到公众号草稿箱" style={{ marginBottom: 16 }}>
          <Alert
            type="info"
            showIcon
            message="选择任意历史报告中的适合条目，指定成稿形态后手工推送到公众号草稿箱；公众号 AppID / AppSecret 在系统设置中配置。单条成稿需调用 LLM，约需 2~5 分钟。"
            style={{ marginBottom: 16 }}
          />
          <Space wrap size={12} align="center">
            <Select
              style={{ width: 240 }}
              placeholder="选择报告"
              value={manualReportId ?? undefined}
              options={reports.map((r) => ({
                value: r.id,
                label: `#${r.id} · ${r.date} · ${r.itemsCount}条`,
              }))}
              onChange={(id: number) => {
                const r = reports.find((x) => x.id === id) || null;
                setManualReportId(id);
                const first = r ? parseReportContent(r.content).find((i) => i.suitable) : null;
                setManualIndex(first ? first.index : null);
                setManualForm(first?.form || '');
                setManualResult(null);
              }}
            />
            <Select
              style={{ width: 400 }}
              placeholder="选择要推送的条目"
              value={manualIndex ?? undefined}
              options={manualItems.map((i) => ({
                value: i.index,
                label: `#${i.index} [${i.priority || '-'}] ${(i.sourceTitle || '').slice(0, 46)}`,
              }))}
              onChange={(idx: number) => {
                setManualIndex(idx);
                const item = manualItems.find((i) => i.index === idx);
                setManualForm(item?.form || '');
                setManualResult(null);
              }}
            />
            <Select
              style={{ width: 160 }}
              placeholder="成稿形态"
              value={manualForm}
              options={formOptions}
              onChange={(v: string) => setManualForm(v)}
            />
            <Button
              type="primary"
              icon={<SendOutlined />}
              loading={publishing}
              disabled={!manualReportId || manualIndex === null}
              onClick={handleManualPublish}
            >
              推送到公众号草稿箱
            </Button>
          </Space>
          {manualResult && (
            <Alert
              style={{ marginTop: 16 }}
              type={manualResult.ok ? 'success' : 'error'}
              showIcon
              message={manualResult.text}
              action={manualResult.ok ? (
                <Button size="small" type="link" onClick={() => navigate('/published-articles')}>
                  查看已推送文章
                </Button>
              ) : undefined}
            />
          )}
        </Card>
      </div>

      {/* 候选文章 */}
      <Card title="选题窗口内的候选文章" style={{ marginBottom: 16 }}>
        <Table
          columns={candidateColumns}
          dataSource={candidates}
          rowKey={(r: CandidateEntry) => r.news?.id ?? 0}
          loading={loading}
          pagination={{ pageSize: 10, showSizeChanger: false }}
          size="small"
          scroll={{ x: 800 }}
          locale={{ emptyText: <Empty description="暂无收藏文章" /> }}
        />
      </Card>

      {/* 历史报告 */}
      <Card title="历史选题报告">
        <Table
          columns={reportColumns}
          dataSource={reports}
          rowKey="id"
          pagination={{ pageSize: 10, showSizeChanger: false }}
          size="small"
          locale={{ emptyText: <Empty description="暂无历史报告，先点击「生成选题报告」" /> }}
        />
      </Card>
    </div>
  );
};

export default JiafangReport;
