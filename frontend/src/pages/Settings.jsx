import React, { useState, useEffect } from 'react';
import { 
  Card, 
  Form, 
  Input, 
  Button, 
  Space, 
  Divider, 
  Typography, 
  message, 
  Tabs,
  Spin,
  Alert,
  Switch
} from 'antd';
import { 
  SaveOutlined, 
  ExperimentOutlined,
  ReloadOutlined,
  SettingOutlined
} from '@ant-design/icons';

const { Title } = Typography;
const { TextArea } = Input;

const Settings = () => {
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [configs, setConfigs] = useState({});
  const [initialized, setInitialized] = useState(false);

  // 获取配置
  const fetchConfigs = async () => {
    setLoading(true);
    try {
      const response = await fetch('/api/config');
      const data = await response.json();
      
      if (data.success) {
        setConfigs(data.data);
        
        // 设置表单初始值
        const initialValues = {
          llmApiUrl: data.data.llm_api_url || 'https://api.deepseek.com/v1/chat/completions',
          llmApiKey: data.data.llm_api_key || '',
          llmModel: data.data.llm_model || 'deepseek-chat',
          imageLlmApiUrl: data.data.image_llm_api_url || '',
          imageLlmApiKey: data.data.image_llm_api_key || '',
          imageLlmModel: data.data.image_llm_model || '',
          ttsApiUrl: data.data.tts_api_url || 'wss://cbm01.cn-huabei-1.xf-yun.com/v1/private/mcd9m97e6',
          ttsAppId: data.data.tts_app_id || '',
          ttsApiKey: data.data.tts_api_key || '',
          ttsApiSecret: data.data.tts_api_secret || '',
          ttsVoice: data.data.tts_voice || 'x5_lingfeiyi_flow',
          ttsVoiceHost: data.data.tts_voice_host || 'alloy',
          ttsVoiceGuest: data.data.tts_voice_guest || 'nova',
          rssFetchInterval: data.data.rss_fetch_interval || 3600000,
          newsRetentionHours: data.data.news_retention_hours || 24,
          dialogueNewsCount: data.data.dialogue_news_count || 5,
          dialogueRounds: data.data.dialogue_rounds || 8,
          httpProxy: data.data.http_proxy || '',
          httpsProxy: data.data.https_proxy || '',
          noProxy: data.data.no_proxy || '',
          httpProxyEnabled: data.data.http_proxy_enabled || false,
          httpProxyUrl: data.data.http_proxy_url || '',
          proxyDomains: data.data.proxy_domains || '',
          wechatMpAppId: data.data.wechat_mp_app_id || '',
          wechatMpAppSecret: data.data.wechat_mp_app_secret || '',
        };
        
        form.setFieldsValue(initialValues);
        setInitialized(true);
      } else {
        message.error('获取配置失败');
      }
    } catch (error) {
      console.error('获取配置失败:', error);
      message.error('获取配置失败');
    } finally {
      setLoading(false);
    }
  };

  // 组件加载时获取配置
  useEffect(() => {
    fetchConfigs();
  }, []);

  // 保存设置
  const handleSave = async (values) => {
    setSaving(true);
    try {
      const response = await fetch('/api/config/system', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
        },
        body: JSON.stringify(values),
      });

      const result = await response.json();
      
      if (result.success) {
        message.success('设置保存成功');
        // 重新获取配置
        fetchConfigs();
      } else {
        message.error(`保存失败: ${result.message}`);
      }
    } catch (error) {
      console.error('保存设置失败:', error);
      message.error('保存设置失败');
    } finally {
      setSaving(false);
    }
  };

  // 测试LLM连接
  const handleTestLLM = async () => {
    const values = form.getFieldsValue(['llmApiUrl', 'llmApiKey', 'llmModel']);
    
    if (!values.llmApiUrl || !values.llmApiKey || !values.llmModel) {
      message.error('请先填写LLM API配置');
      return;
    }

    message.loading('正在测试LLM连接...', 0);
    try {
      const response = await fetch('/api/config/test/llm', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
        },
        body: JSON.stringify({
          apiUrl: values.llmApiUrl,
          apiKey: values.llmApiKey,
          model: values.llmModel,
        }),
      });

      const result = await response.json();
      message.destroy();
      
      if (result.success) {
        message.success(`LLM连接测试成功！响应时间: ${result.data.responseTime}ms`);
      } else {
        message.error(`LLM连接测试失败: ${result.message}`);
      }
    } catch (error) {
      message.destroy();
      console.error('测试LLM连接失败:', error);
      message.error('测试LLM连接失败');
    }
  };

  // 测试图片生成模型连接
  const handleTestImageLLM = async () => {
    const values = form.getFieldsValue(['imageLlmApiUrl', 'imageLlmApiKey', 'imageLlmModel']);
    if (!values.imageLlmApiUrl || !values.imageLlmModel) {
      message.error('请先填写图片模型 API 地址与模型名称');
      return;
    }

    message.loading('正在测试图片模型连接（会生成一张测试图）...', 0);
    try {
      const response = await fetch('/api/config/test/image-llm', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          apiUrl: values.imageLlmApiUrl,
          apiKey: values.imageLlmApiKey || '',
          model: values.imageLlmModel,
        }),
      });
      const result = await response.json();
      message.destroy();
      const payload = result.data || {};
      if (result.success && payload.success) {
        message.success(`图片模型连接测试成功！响应时间: ${payload.responseTime}ms`);
      } else {
        message.error(`图片模型测试失败: ${payload.message || result.message}`);
      }
    } catch (error) {
      message.destroy();
      console.error('测试图片模型失败:', error);
      message.error('测试图片模型失败');
    }
  };

  // 测试TTS连接
  const handleTestTTS = async () => {
    const values = form.getFieldsValue(['ttsApiUrl', 'ttsAppId', 'ttsApiKey', 'ttsApiSecret', 'ttsVoice']);
    
    if (!values.ttsApiUrl || !values.ttsAppId || !values.ttsApiKey || !values.ttsApiSecret || !values.ttsVoice) {
      message.error('请先填写完整的TTS API配置');
      return;
    }

    message.loading('正在测试TTS连接...', 0);
    try {
      const response = await fetch('/api/config/test/tts', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
        },
        body: JSON.stringify({
          apiUrl: values.ttsApiUrl,
          appId: values.ttsAppId,
          apiKey: values.ttsApiKey,
          apiSecret: values.ttsApiSecret,
          voice: values.ttsVoice,
        }),
      });

      const result = await response.json();
      message.destroy();
      
      if (result.success) {
        message.success(`TTS连接测试成功！响应时间: ${result.data.responseTime}ms`);
      } else {
        message.error(`TTS连接测试失败: ${result.message}`);
      }
    } catch (error) {
      message.destroy();
      console.error('测试TTS连接失败:', error);
      message.error('测试TTS连接失败');
    }
  };

  // 验证公众号凭证（先保存当前输入，再调用微信 access_token 接口）
  const handleTestWeChat = async () => {
    const values = form.getFieldsValue(['wechatMpAppId', 'wechatMpAppSecret']);
    if (!values.wechatMpAppId || !values.wechatMpAppSecret) {
      message.error('请先填写公众号 AppID 和 AppSecret');
      return;
    }

    message.loading('正在验证公众号凭证...', 0);
    try {
      const saveRes = await fetch('/api/config/system', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(values),
      });
      const saveData = await saveRes.json();
      if (!saveData.success) {
        message.destroy();
        message.error(`保存公众号凭证失败: ${saveData.message || ''}`);
        return;
      }

      const res = await fetch('/api/wechat-mp/test-token', { method: 'POST' });
      const result = await res.json();
      message.destroy();
      if (result.success) {
        message.success(result.data?.message || '公众号凭证验证成功');
      } else {
        message.error(`公众号凭证验证失败: ${result.message || '未知错误'}`);
      }
    } catch (error) {
      message.destroy();
      console.error('验证公众号凭证失败:', error);
      message.error('验证公众号凭证失败');
    }
  };

  // 重置为默认值
  const handleReset = async () => {
    try {
      const response = await fetch('/api/config/reset', {
        method: 'POST',
      });

      const result = await response.json();
      
      if (result.success) {
        message.success('配置已重置为默认值');
        // 重新获取配置
        fetchConfigs();
      } else {
        message.error(`重置失败: ${result.message}`);
      }
    } catch (error) {
      console.error('重置配置失败:', error);
      message.error('重置配置失败');
    }
  };

  const items = [
    {
      key: '1',
      label: 'API配置',
      children: (
        <div>
          <Alert
            message="API配置说明"
            description="大语言模型分为「文本推理模型」与「图片生成模型」两套，均保存在 MySQL 系统设置中（API 密钥加密存储）。文本模型用于选题报告、对话与成稿；图片模型用于生成微信公众号推文的两张文中图。科大讯飞 TTS 需要 WebSocket 连接，请按格式 'appId:apiKey:apiSecret' 配置密钥。"
            type="info"
            showIcon
            style={{ marginBottom: 16 }}
          />

          <Title level={4}>文本推理模型配置（选题 / 对话 / 成稿）</Title>
          <Form.Item
            name="llmApiUrl"
            label="推理模型 API地址"
            rules={[{ required: true, message: '请输入推理模型 API地址' }]}
          >
            <Input placeholder="http://192.168.1.49:8181/v1/chat/completions" />
          </Form.Item>
          <Form.Item
            name="llmApiKey"
            label="推理模型 API密钥"
            rules={[{ required: true, message: '请输入推理模型 API密钥' }]}
          >
            <Input.Password placeholder="请输入推理模型 API密钥" autoComplete="new-password" />
          </Form.Item>
          <Form.Item
            name="llmModel"
            label="推理模型名称"
            rules={[{ required: true, message: '请输入推理模型名称' }]}
          >
            <Input placeholder="lobster-default" />
          </Form.Item>
          <Space>
            <Button icon={<ExperimentOutlined />} onClick={handleTestLLM}>
              测试推理模型
            </Button>
          </Space>

          <Divider />

          <Title level={4}>图片生成模型配置（公众号推文文中图）</Title>
          <Alert
            message="图片模型说明"
            description="推送微信公众号文章时，系统会读取这里的地址与模型生成两张文中图并上传至微信正文图床。可填写 Base URL（如 http://192.168.1.49:8181/v1，系统自动补 /images/generations）或完整端点。未配置或生成失败时，推文会降级为无图正文继续发布。"
            type="info"
            showIcon
            style={{ marginBottom: 16 }}
          />
          <Form.Item
            name="imageLlmApiUrl"
            label="图片模型 API地址"
            extra="OpenAI 兼容图像接口地址，支持 /v1 或 /v1/images/generations"
          >
            <Input placeholder="http://192.168.1.49:8181/v1/images/generations" />
          </Form.Item>
          <Form.Item
            name="imageLlmApiKey"
            label="图片模型 API密钥"
            extra="可与推理模型相同；留空表示不带 Bearer 鉴权"
          >
            <Input.Password placeholder="请输入图片模型 API密钥" autoComplete="new-password" />
          </Form.Item>
          <Form.Item
            name="imageLlmModel"
            label="图片模型名称"
            extra="例如 qwen-image-2.1-pro；需要代理套餐允许调用该模型"
          >
            <Input placeholder="qwen-image-2.1-pro" />
          </Form.Item>
          <Space>
            <Button icon={<ExperimentOutlined />} onClick={handleTestImageLLM}>
              测试图片模型
            </Button>
          </Space>

          <Divider />

          <Title level={4}>科大讯飞 TTS API配置</Title>
          <Form.Item
            name="ttsApiUrl"
            label="TTS API地址"
            rules={[{ required: true, message: '请输入TTS API地址' }]}
          >
            <Input placeholder="wss://cbm01.cn-huabei-1.xf-yun.com/v1/private/mcd9m97e6" />
          </Form.Item>
          <Form.Item
            name="ttsAppId"
            label="TTS App ID"
            rules={[{ required: true, message: '请输入TTS App ID' }]}
          >
            <Input placeholder="请输入科大讯飞App ID" />
          </Form.Item>
          <Form.Item
            name="ttsApiKey"
            label="TTS API Key"
            rules={[{ required: true, message: '请输入TTS API Key' }]}
          >
            <Input.Password placeholder="请输入科大讯飞API Key" />
          </Form.Item>
          <Form.Item
            name="ttsApiSecret"
            label="TTS API Secret"
            rules={[{ required: true, message: '请输入TTS API Secret' }]}
          >
            <Input.Password placeholder="请输入科大讯飞API Secret" />
          </Form.Item>
          <Form.Item
            name="ttsVoice"
            label="TTS发音人"
            rules={[{ required: true, message: '请输入TTS发音人' }]}
            extra="常用发音人: x5_lingfeiyi_flow, xiaoyan, aisxping, asdf_viola 等"
          >
            <Input placeholder="x5_lingfeiyi_flow" />
          </Form.Item>
          <Form.Item
            name="ttsVoiceHost"
            label="TTS发音人（主持人）"
            rules={[{ required: true, message: '请输入主持人发音人' }]}
            extra="主持人音色，建议选择男声：alloy, echo, fable, onyx 等"
          >
            <Input placeholder="alloy" />
          </Form.Item>
          <Form.Item
            name="ttsVoiceGuest"
            label="TTS发音人（嘉宾）"
            rules={[{ required: true, message: '请输入嘉宾发音人' }]}
            extra="嘉宾音色，建议选择女声：nova, shimmer 等"
          >
            <Input placeholder="nova" />
          </Form.Item>
          <Space>
            <Button icon={<ExperimentOutlined />} onClick={handleTestTTS}>
              测试TTS连接
            </Button>
          </Space>
        </div>
      ),
    },
    {
      key: '2',
      label: '系统配置',
      children: (
        <div>
          <Title level={4}>微信公众号推送配置</Title>
          <Alert
            message="模型配置位置"
            description="文本推理模型与图片生成模型（各含 URL、API 密钥、模型名称）已拆分为两组，位于「API配置」标签页，均保存在 MySQL 系统设置中。"
            type="info"
            showIcon
            style={{ marginBottom: 16 }}
          />
          <Alert
            message="公众号凭证说明"
            description="此处配置的 AppID 与 AppSecret 保存在 MySQL 系统设置中（AppSecret 加密存储），优先级高于旧版公众号配置，甲方视觉选题报告推送时直接读取。请确保公众号 IP 白名单包含本机公网出口 IP（当前直连出口：120.87.142.192）。"
            type="info"
            showIcon
            style={{ marginBottom: 16 }}
          />
          <Form.Item
            name="wechatMpAppId"
            label="公众号 AppID"
            extra="微信公众平台 → 开发 → 基本配置 → 开发者ID(AppID)"
          >
            <Input placeholder="wx..." />
          </Form.Item>
          <Form.Item
            name="wechatMpAppSecret"
            label="公众号 AppSecret"
            extra="微信公众平台 → 开发 → 基本配置 → 开发者密码(AppSecret)；留空则不启用公众号推送"
          >
            <Input.Password placeholder="请输入公众号 AppSecret" autoComplete="new-password" />
          </Form.Item>
          <Space>
            <Button icon={<ExperimentOutlined />} onClick={handleTestWeChat}>
              验证公众号凭证
            </Button>
          </Space>

          <Divider />

          <Title level={4}>RSS抓取配置</Title>
          <Form.Item
            name="rssFetchInterval"
            label="RSS抓取间隔(毫秒)"
            rules={[{ required: true, message: '请输入抓取间隔' }]}
          >
            <Input placeholder="3600000" />
          </Form.Item>
          <Form.Item
            name="newsRetentionHours"
            label="新闻保留时间(小时)"
            rules={[{ required: true, message: '请输入保留时间' }]}
          >
            <Input placeholder="24" />
          </Form.Item>

          <Divider />

          <Title level={4}>对话生成配置</Title>
          <Form.Item
            name="dialogueNewsCount"
            label="对话使用的新闻数量"
            rules={[{ required: true, message: '请输入新闻数量' }]}
          >
            <Input placeholder="5" />
          </Form.Item>
          <Form.Item
            name="dialogueRounds"
            label="对话轮次"
            rules={[{ required: true, message: '请输入对话轮次' }]}
          >
            <Input placeholder="8" />
          </Form.Item>

          <Divider />

          <Title level={4}>网络代理配置（可选）</Title>
          <Alert
            message="代理配置说明"
            description="RSS 抓取按域名分流：开启代理后，只有海外域名（内置列表 + 下方自定义域名）走代理，国内源保持直连。代理仅用于 RSS 抓取，不影响 LLM 与公众号推送。"
            type="info"
            showIcon
            style={{ marginBottom: 16 }}
          />
          <Form.Item
            name="httpProxyEnabled"
            label="启用HTTP代理"
            valuePropName="checked"
          >
            <Switch />
          </Form.Item>
          <Form.Item
            name="httpProxyUrl"
            label="HTTP代理地址"
            rules={[
              ({ getFieldValue }) => ({
                validator(_, value) {
                  if (!getFieldValue('httpProxyEnabled') || value) {
                    return Promise.resolve();
                  }
                  return Promise.reject(new Error('启用HTTP代理时，代理地址不能为空'));
                },
              }),
            ]}
          >
            <Input placeholder="http://proxy.example.com:8080" />
          </Form.Item>
          <Form.Item
            name="proxyDomains"
            label="走代理的海外域名（逗号分隔）"
            extra="仅列表中的域名及其子域名走代理，其余 RSS 源保持直连；内置包含 youtube.com、substack.com、github.com、openai.com 等海外站点，留空则使用内置列表"
          >
            <Input.TextArea rows={2} placeholder="youtube.com, substack.com, latent.space" />
          </Form.Item>
          <Form.Item
            name="httpProxy"
            label="HTTP代理地址（旧版兼容）"
          >
            <Input placeholder="http://proxy.example.com:8080" />
          </Form.Item>
          <Form.Item
            name="httpsProxy"
            label="HTTPS代理地址"
          >
            <Input placeholder="https://proxy.example.com:8080" />
          </Form.Item>
          <Form.Item
            name="noProxy"
            label="不使用代理的地址"
          >
            <Input placeholder="localhost,127.0.0.1,.example.com" />
          </Form.Item>
        </div>
      ),
    },
  ];

  if (loading) {
    return (
      <div style={{ padding: '24px', textAlign: 'center' }}>
        <Spin size="large" />
        <div style={{ marginTop: 16 }}>正在加载配置...</div>
      </div>
    );
  }

  return (
    <div style={{ padding: '24px' }}>
      <Card>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 16 }}>
          <Title level={2} style={{ margin: 0 }}>
            <SettingOutlined /> 系统设置
          </Title>
          <Space>
            <Button 
              icon={<ReloadOutlined />} 
              onClick={fetchConfigs}
              loading={loading}
            >
              刷新配置
            </Button>
            <Button 
              onClick={handleReset}
              danger
            >
              重置默认值
            </Button>
          </Space>
        </div>
        
        {initialized && (
          <Form
            form={form}
            layout="vertical"
            onFinish={handleSave}
          >
            <Tabs items={items} />
            
            <Divider />
            
            <Form.Item>
              <Space>
                <Button 
                  type="primary" 
                  htmlType="submit" 
                  icon={<SaveOutlined />}
                  loading={saving}
                >
                  保存设置
                </Button>
              </Space>
            </Form.Item>
          </Form>
        )}
      </Card>
    </div>
  );
};

export default Settings; 