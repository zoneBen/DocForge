<script setup lang="ts">
import { ConfigProvider } from 'ant-design-vue';

const theme = {
  token: {
    colorPrimary: '#1677ff',
    colorInfo: '#1677ff',
    colorSuccess: '#22a06b',
    colorWarning: '#d98b1f',
    colorError: '#e5484d',
    colorText: '#2b3038',
    colorTextSecondary: '#667085',
    colorTextHeading: '#1f2530',
    colorBgContainer: '#ffffff',
    colorBgLayout: '#f4f6f9',
    colorBorder: '#e6e9ef',
    colorBorderSecondary: '#eef0f4',
    borderRadius: 8,
    controlHeight: 34,
    fontFamily: '"Microsoft YaHei", "PingFang SC", "Segoe UI", "Hiragino Sans GB", sans-serif',
  },
  components: {
    Button: { primaryShadow: 'none', fontWeight: 600, fontWeightStrong: 600 },
    Input: { activeShadow: '0 0 0 3px rgba(22,119,255,0.12)' },
    Table: { headerBg: '#f7f9fc', headerColor: '#4b5563', rowHoverBg: '#f3f8ff', cellPaddingBlock: 10 },
    Modal: { titleFontSize: 16 },
  },
};
</script>

<template>
  <ConfigProvider :theme="theme">
    <RouterView />
  </ConfigProvider>
</template>
