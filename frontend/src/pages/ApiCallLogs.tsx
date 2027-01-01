import React, { useState, useEffect } from 'react';
import {
  Card, Table, Tag, Space, Select, Input, Statistic, Row, Col, Typography, message, Empty, Tooltip,
} from 'antd';
import {
  ApiOutlined, ReloadOutlined, GlobalOutlined, UserOutlined, CalendarOutlined,
} from '@ant-design/icons';

const { Title, Text } = Typography;

interface CallLog {
  id: number;
  agentName: string;
  ip: string;
  country?: string;
  countryIso?: string;
  endpoint: string;
  method: string;
  status: number;
  createdAt: string;
}

interface AgentStat {
  agentName: string;
  calls: number;
  lastIP: string;
  lastCountry?: string;
  lastCountryIso?: string;
  lastCall: string;
}

interface DayStat {
  day: string;
  calls: number;
}

const API_BASE = '/api/openapi';

// ISO 代码转国旗 emoji
const flagEmoji = (iso?: string) => {
  if (!iso || iso.length !== 2) return '🌐';
  return String.fromCodePoint(...iso.toUpperCase().split('').map((c) => 127397 + c.charCodeAt(0)));
};

const ApiCallLogs: React.FC = () => {
  const [loading, setLoading] = useState(false);
  const [logs, setLogs] = useState<CallLog[]>([]);
  const [stats, setStats] = useState<{
    totalCalls: number;
    byAgent: AgentStat[];
    byDay: DayStat[];
  } | null>(null);
  const [days, setDays] = useState(7);

  const fetchData = async () => {
    setLoading(true);
    try {
      const [logsRes, statsRes] = await Promise.all([
        fetch(`${API_BASE}/calls?limit=200`),
        fetch(`${API_BASE}/stats/calls?days=${days}`),
      ]);
      const logsData = await logsRes.json();
      const statsData = await statsRes.json();
      if (logsData.success) setLogs(logsData.logs || []);
      if (statsData.success) setStats(statsData);
    } catch (err) {
      message.error('加载调用记录失败');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    fetchData();
  }, [days]);

  const agentColor = (name: string) => {
    if (name === 'anonymous') return 'orange';
    if (name.includes('test') || name.includes('check')) return 'blue';
    return 'green';
  };

  const columns = [
    {
      title: '时间',
      dataIndex: 'createdAt',
      key: 'createdAt',
      width: 170,
      render: (t: string) => new Date(t).toLocaleString('zh-CN'),
    },
    {
      title: 'Agent',
      dataIndex: 'agentName',
      key: 'agentName',
      width: 160,
      render: (name: string) => <Tag color={agentColor(name)}>{name || 'anonymous'}</Tag>,
    },
    {
      title: 'IP',
      dataIndex: 'ip',
      key: 'ip',
      width: 150,
      render: (ip: string) => (
        <Tooltip title={ip}>
          <Text copyable={{ text: ip }} style={{ fontSize: 12 }}>{ip}</Text>
        </Tooltip>
      ),
    },
    {
      title: '国家',
      dataIndex: 'country',
      key: 'country',
      width: 130,
      render: (country: string, record: CallLog) => (
        <span>{flagEmoji(record.countryIso)} {country || '未知'}</span>
      ),
    },
    {
      title: '接口',
      dataIndex: 'endpoint',
      key: 'endpoint',
      render: (ep: string) => <Text code style={{ fontSize: 12 }}>{ep}</Text>,
    },
    {
      title: '状态',
      dataIndex: 'status',
      key: 'status',
      width: 80,
      render: (s: number) => <Tag color={s < 400 ? 'green' : 'red'}>{s}</Tag>,
    },
  ];

  const agentColumns = [
    {
      title: 'Agent',
      dataIndex: 'agentName',
      key: 'agentName',
      render: (name: string) => <Tag color={agentColor(name)}>{name}</Tag>,
    },
    { title: '调用次数', dataIndex: 'calls', key: 'calls', sorter: (a: any, b: any) => a.calls - b.calls },
    { title: '最近 IP', dataIndex: 'lastIP', key: 'lastIP' },
    {
      title: '国家',
      dataIndex: 'lastCountry',
      key: 'lastCountry',
      render: (country: string, record: AgentStat) => (
        <span>{flagEmoji(record.lastCountryIso)} {country || '未知'}</span>
      ),
    },
    {
      title: '最近调用',
      dataIndex: 'lastCall',
      key: 'lastCall',
      render: (t: string) => (t && t.startsWith('0001') ? '—' : new Date(t).toLocaleString('zh-CN')),
    },
  ];

  return (
    <div style={{ padding: 24 }}>
      <Card>
        <Space style={{ marginBottom: 16, justifyContent: 'space-between', width: '100%' }}>
          <Space>
            <ApiOutlined style={{ fontSize: 24, color: '#1890ff' }} />
            <Title level={4} style={{ margin: 0 }}>开放 API 调用记录</Title>
            <Text type="secondary">外部 Agent 对 /open/v1/* 的调用（免登录，X-Agent-Name 自报身份）</Text>
          </Space>
          <Space>
            <Select value={days} onChange={setDays} style={{ width: 120 }}>
              <Select.Option value={1}>最近 1 天</Select.Option>
              <Select.Option value={7}>最近 7 天</Select.Option>
              <Select.Option value={30}>最近 30 天</Select.Option>
              <Select.Option value={90}>最近 90 天</Select.Option>
            </Select>
            <ReloadOutlined onClick={fetchData} spin={loading} style={{ fontSize: 18, cursor: 'pointer' }} />
          </Space>
        </Space>

        {stats && (
          <Row gutter={16} style={{ marginBottom: 24 }}>
            <Col span={6}>
              <Card size="small">
                <Statistic
                  title={<span><ApiOutlined /> 总调用（{days}天）</span>}
                  value={stats.totalCalls}
                  valueStyle={{ color: '#1890ff' }}
                />
              </Card>
            </Col>
            <Col span={6}>
              <Card size="small">
                <Statistic
                  title={<span><UserOutlined /> 独立 Agent</span>}
                  value={(stats.byAgent || []).length}
                  valueStyle={{ color: '#52c41a' }}
                />
              </Card>
            </Col>
            <Col span={6}>
              <Card size="small">
                <Statistic
                  title={<span><GlobalOutlined /> 今日调用</span>}
                  value={(stats.byDay || []).find((d) => d.day === new Date().toISOString().slice(0, 10))?.calls || 0}
                  valueStyle={{ color: '#faad14' }}
                />
              </Card>
            </Col>
            <Col span={6}>
              <Card size="small">
                <Statistic
                  title={<span><CalendarOutlined /> 昨日调用</span>}
                  value={(stats.byDay || []).find((d) => d.day === new Date(Date.now() - 86400000).toISOString().slice(0, 10))?.calls || 0}
                />
              </Card>
            </Col>
          </Row>
        )}

        <Title level={5} style={{ marginTop: 8 }}>最近调用明细</Title>
        <Table
          columns={columns}
          dataSource={logs}
          rowKey="id"
          loading={loading}
          size="small"
          pagination={{ pageSize: 20, showTotal: (t) => `共 ${t} 条` }}
          locale={{ emptyText: <Empty description="暂无调用记录" /> }}
        />

        {stats && (stats.byAgent || []).length > 0 && (
          <>
            <Title level={5} style={{ marginTop: 24 }}>按 Agent 统计</Title>
            <Table
              columns={agentColumns}
              dataSource={stats.byAgent}
              rowKey="agentName"
              size="small"
              pagination={false}
            />
          </>
        )}
      </Card>
    </div>
  );
};

export default ApiCallLogs;
