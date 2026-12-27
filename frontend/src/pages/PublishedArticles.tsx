import React, { useState, useEffect, useRef } from 'react';
import {
  Card, Table, Button, Space, Tag, Typography, message, Input, Select,
  Alert, Spin, Empty, Divider,
} from 'antd';
import {
  ArrowLeftOutlined, EyeOutlined, ReloadOutlined, SyncOutlined, SearchOutlined,
} from '@ant-design/icons';

const { Title, Text } = Typography;

const formColor = {
  '公众号长文': 'blue',
  '单人口播': 'green',
  '对话稿': 'gold',
};

const PublishedArticles = () => {
  const [articles, setArticles] = useState([]);
  const [loading, setLoading] = useState(false);
  const [syncingId, setSyncingId] = useState(null);
  const [syncingAll, setSyncingAll] = useState(false);
  const [keyword, setKeyword] = useState('');
  const [formFilter, setFormFilter] = useState('');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(15);
  const [activeId, setActiveId] = useState(null);
  const [detail, setDetail] = useState(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [barLeft, setBarLeft] = useState(0);
  const [barHeight, setBarHeight] = useState(64);
  const barRef = useRef(null);

  // 固定返回栏与左侧主内容区对齐（侧边栏展开/折叠、手机端自动适配）
  useEffect(() => {
    if (activeId === null) return;
    const updateLayout = () => {
      const layout = document.querySelector('.main-layout');
      setBarLeft(layout ? layout.getBoundingClientRect().left : 0);
      if (barRef.current) setBarHeight(barRef.current.offsetHeight);
    };
    updateLayout();
    window.addEventListener('resize', updateLayout);
    const ro = typeof ResizeObserver !== 'undefined' ? new ResizeObserver(updateLayout) : null;
    const layout = document.querySelector('.main-layout');
    if (ro && layout) ro.observe(layout);
    return () => {
      window.removeEventListener('resize', updateLayout);
      if (ro) ro.disconnect();
    };
  }, [activeId]);

  const fetchArticles = async () => {
    setLoading(true);
    try {
      const res = await fetch('/api/jiafang/pushed?limit=100');
      const data = await res.json();
      if (data.success) {
        setArticles(data.articles || []);
      } else {
        message.error(data.error || '获取已推送文章失败');
      }
    } catch (e) {
      console.error(e);
      message.error('获取已推送文章失败');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    fetchArticles();
  }, []);

  const loadDetail = async (id) => {
    setDetailLoading(true);
    setDetail(null);
    try {
      const res = await fetch(`/api/jiafang/pushed/${id}`);
      const data = await res.json();
      if (data.success) {
        setDetail(data.article);
      } else {
        message.error(data.error || '获取文章详情失败');
      }
    } catch (e) {
      console.error(e);
      message.error('获取文章详情失败');
    } finally {
      setDetailLoading(false);
    }
  };

  useEffect(() => {
    if (activeId !== null) {
      loadDetail(activeId);
    }
  }, [activeId]);

  const openDetail = (id) => {
    setActiveId(id);
    window.scrollTo(0, 0);
  };

  const backToList = () => {
    setActiveId(null);
    setDetail(null);
    window.scrollTo(0, 0);
  };

  const syncOne = async (id) => {
    setSyncingId(id);
    try {
      const res = await fetch(`/api/jiafang/pushed/${id}/sync`, { method: 'POST' });
      const data = await res.json();
      if (data.success) {
        message.success('正文已从微信草稿箱同步');
        fetchArticles();
        if (activeId === id) {
          setDetail(data.article);
        }
      } else {
        message.error(`同步失败：${data.error || '未知错误'}`);
      }
    } catch (e) {
      console.error(e);
      message.error('同步失败：网络异常');
    } finally {
      setSyncingId(null);
    }
  };

  const syncAll = async () => {
    setSyncingAll(true);
    try {
      const res = await fetch('/api/jiafang/pushed/sync-all', { method: 'POST' });
      const data = await res.json();
      if (data.success) {
        if (data.failed > 0) {
          message.warning(`同步完成：成功 ${data.synced} 篇，失败 ${data.failed} 篇（${(data.errors || []).slice(0, 2).join('；')}）`);
        } else {
          message.success(`同步完成：共 ${data.synced} 篇`);
        }
        fetchArticles();
        if (activeId !== null) loadDetail(activeId);
      } else {
        message.error(data.error || '批量同步失败');
      }
    } catch (e) {
      console.error(e);
      message.error('批量同步失败：网络异常');
    } finally {
      setSyncingAll(false);
    }
  };

  const filtered = articles.filter((a) => {
    const kw = keyword.trim().toLowerCase();
    const matchKw = !kw
      || (a.title || '').toLowerCase().includes(kw)
      || (a.sourceTitle || '').toLowerCase().includes(kw)
      || (a.mediaId || '').toLowerCase().includes(kw);
    const matchForm = !formFilter || a.form === formFilter;
    return matchKw && matchForm;
  });

  const columns = [
    { title: 'ID', dataIndex: 'id', key: 'id', width: 65 },
    {
      title: '成稿标题',
      dataIndex: 'title',
      key: 'title',
      ellipsis: true,
      render: (v: string, r) => <Button type="link" style={{ padding: 0, textAlign: 'left' }} onClick={() => openDetail(r.id)}>{v || '-'}</Button>,
    },
    { title: '原始素材', dataIndex: 'sourceTitle', key: 'sourceTitle', width: 240, ellipsis: true, render: (v: string) => v || '-' },
    {
      title: '形态',
      dataIndex: 'form',
      key: 'form',
      width: 110,
      render: (v: string) => (v ? <Tag color={formColor[v] || 'default'}>{v}</Tag> : '-'),
    },
    {
      title: '推送时间',
      dataIndex: 'pushedAt',
      key: 'pushedAt',
      width: 160,
      render: (v: string) => (v ? new Date(v).toLocaleString() : '-'),
    },
    {
      title: '正文',
      key: 'hasContent',
      width: 100,
      render: (_, r) => (r.hasContent
        ? <Tag color="success">已保存</Tag>
        : <Tag color="warning">待同步</Tag>),
    },
    {
      title: '操作',
      key: 'actions',
      width: 200,
      render: (_, r) => (
        <Space size={4}>
          <Button type="link" size="small" icon={<EyeOutlined />} onClick={() => openDetail(r.id)}>
            查看正文
          </Button>
          {!r.hasContent && (
            <Button
              type="link"
              size="small"
              icon={<SyncOutlined />}
              loading={syncingId === r.id}
              onClick={() => syncOne(r.id)}
            >
              同步
            </Button>
          )}
        </Space>
      ),
    },
  ];

  // 详情页：页面头部固定「返回列表」，无需刷新即可回到列表
  if (activeId !== null) {
    return (
      <div style={{ padding: '24px', paddingTop: barHeight + 16 }}>
        <div ref={barRef} className="published-detail-bar" style={{ left: barLeft }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 12, maxWidth: 1200, margin: '0 auto' }}>
            <Button
              type="primary"
              size="large"
              icon={<ArrowLeftOutlined />}
              onClick={backToList}
              style={{ flexShrink: 0 }}
            >
              返回列表
            </Button>
            <div style={{ minWidth: 0, flex: 1 }}>
              <div style={{
                fontWeight: 600,
                fontSize: 16,
                overflow: 'hidden',
                textOverflow: 'ellipsis',
                whiteSpace: 'nowrap',
              }}>
                {detail ? detail.title : '文章正文'}
              </div>
              <Text type="secondary" style={{ fontSize: 12 }}>
                已推送公众号文章 · 正文详情
              </Text>
            </div>
            {detail && !detail.content && (
              <Button
                icon={<SyncOutlined />}
                loading={syncingId === detail.id}
                onClick={() => syncOne(detail.id)}
                style={{ flexShrink: 0 }}
              >
                同步正文
              </Button>
            )}
          </div>
        </div>

        <Card style={{ maxWidth: 1200, margin: '0 auto' }}>
          {detailLoading ? (
            <div style={{ textAlign: 'center', padding: 60 }}><Spin size="large" /></div>
          ) : detail ? (
            <div>
              <Space wrap size={4} style={{ marginBottom: 12 }}>
                {detail.form && <Tag color={formColor[detail.form] || 'default'}>{detail.form}</Tag>}
                <Tag color={detail.content ? 'success' : 'warning'}>
                  {detail.content ? '已保存正文' : '暂无本地正文'}
                </Tag>
              </Space>
              <p><Text type="secondary">推送时间：{detail.pushedAt ? new Date(detail.pushedAt).toLocaleString() : '-'}</Text></p>
              {detail.sourceTitle && <p><Text type="secondary">原始素材：{detail.sourceTitle}</Text></p>}
              <p style={{ wordBreak: 'break-all' }}><Text type="secondary">草稿 media_id：{detail.mediaId || '-'}</Text></p>
              {detail.digest && (
                <>
                  <Divider orientation="left" style={{ margin: '12px 0' }}>摘要</Divider>
                  <Text type="secondary" style={{ fontSize: 13 }}>{detail.digest.slice(0, 400)}</Text>
                </>
              )}
              <Divider orientation="left" style={{ margin: '16px 0' }}>公众号正文</Divider>
              {detail.content ? (
                <div
                  className="published-article-html"
                  dangerouslySetInnerHTML={{ __html: detail.content }}
                />
              ) : (
                <div style={{ textAlign: 'center', padding: '40px 0' }}>
                  <Alert
                    type="warning"
                    showIcon
                    message="这篇文章推送时未保存正文"
                    description="可点击下方按钮从微信草稿箱按 media_id 拉回全文（需公众号凭证有效且 IP 在白名单内）。"
                  />
                  <Button
                    type="primary"
                    icon={<SyncOutlined />}
                    style={{ marginTop: 16 }}
                    loading={syncingId === detail.id}
                    onClick={() => syncOne(detail.id)}
                  >
                    从微信草稿箱同步此文
                  </Button>
                </div>
              )}
              <Divider style={{ margin: '24px 0 16px' }} />
              <Button type="primary" size="large" icon={<ArrowLeftOutlined />} onClick={backToList}>
                返回列表
              </Button>
            </div>
          ) : (
            <Empty description="未找到文章" />
          )}
        </Card>
      </div>
    );
  }

  return (
    <div style={{ padding: '24px' }}>
      <Card style={{ marginBottom: 16 }}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 12 }}>
          <Title level={2} style={{ margin: 0 }}>
            已推送公众号文章
          </Title>
          <Space>
            <Button icon={<ReloadOutlined />} loading={loading} onClick={fetchArticles}>
              刷新
            </Button>
            <Button
              type="primary"
              icon={<SyncOutlined />}
              loading={syncingAll}
              onClick={syncAll}
            >
              从微信草稿箱同步正文
            </Button>
          </Space>
        </div>
        <Text type="secondary" style={{ display: 'block', marginTop: 8 }}>
          查看已成功推送到微信公众号草稿箱的文章全文，无需登录微信公众平台。新推送的文章会自动保存正文；早期无正文的记录可点「从微信草稿箱同步正文」补录（需先在系统设置中配置有效的 AppID / AppSecret 与 IP 白名单）。
        </Text>
      </Card>

      <Card>
        <Space wrap style={{ marginBottom: 16 }}>
          <Input
            allowClear
            prefix={<SearchOutlined />}
            placeholder="搜索成稿标题 / 原始素材 / media_id"
            style={{ width: 320 }}
            value={keyword}
            onChange={(e) => { setKeyword(e.target.value); setPage(1); }}
          />
          <Select
            style={{ width: 150 }}
            placeholder="全部形态"
            allowClear
            value={formFilter || undefined}
            onChange={(v) => { setFormFilter(v || ''); setPage(1); }}
            options={[
              { value: '公众号长文', label: '公众号长文' },
              { value: '单人口播', label: '单人口播' },
              { value: '对话稿', label: '对话稿' },
            ]}
          />
          <Text type="secondary">共 {filtered.length} 篇</Text>
        </Space>
        <Table
          columns={columns}
          dataSource={filtered}
          rowKey="id"
          loading={loading}
          size="small"
          pagination={{
            current: page,
            pageSize,
            showSizeChanger: true,
            onChange: (p, ps) => { setPage(p); setPageSize(ps); },
          }}
          scroll={{ x: 1000 }}
          locale={{ emptyText: <Empty description="暂无已推送的公众号文章" /> }}
        />
      </Card>
    </div>
  );
};

export default PublishedArticles;
