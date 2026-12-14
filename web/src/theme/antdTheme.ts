import { theme, type ThemeConfig } from 'antd';

export type ColorScheme = 'light' | 'dark';

/**
 * HaloCanvas Studio Graphite & Optical Cobalt Theme:
 * Follows Impeccable (Operate mode + Typeset) & Hallmark (Modern-Minimal):
 * - Comfortable 14px body scale, 16px section titles, 20-24px headings, 12px metadata floor
 * - 36px standard controls (42px large, 28px compact) with generous table breathing room
 */
export function buildAdminAntdTheme(scheme: ColorScheme): ThemeConfig {
  const isDark = scheme === 'dark';
  return {
    algorithm: isDark ? theme.darkAlgorithm : theme.defaultAlgorithm,
    token: {
      colorPrimary: isDark ? '#4B83F2' : '#1D5BD6',
      colorInfo: isDark ? '#4B83F2' : '#1D5BD6',
      colorSuccess: isDark ? '#2AC38B' : '#0E8A5F',
      colorWarning: isDark ? '#F5A524' : '#B97309',
      colorError: isDark ? '#F46666' : '#C92A2A',
      colorBgLayout: isDark ? '#0D0F14' : '#F5F6F8',
      colorBgContainer: isDark ? '#141720' : '#FFFFFF',
      colorBgElevated: isDark ? '#1B1F2B' : '#FFFFFF',
      colorText: isDark ? '#EDF0F7' : '#13161F',
      colorTextSecondary: isDark ? '#99A1B3' : '#525866',
      colorTextTertiary: isDark ? '#6E778A' : '#7D8494',
      colorBorder: isDark ? '#252A38' : '#E2E5EC',
      colorBorderSecondary: isDark ? '#1D222E' : '#ECEEF3',
      borderRadius: 8,
      borderRadiusLG: 10,
      borderRadiusSM: 6,
      fontSize: 14,
      fontSizeSM: 12,
      fontSizeLG: 16,
      fontSizeHeading3: 24,
      fontSizeHeading4: 20,
      fontSizeHeading5: 16,
      lineHeight: 1.5715,
      controlHeight: 36,
      controlHeightLG: 42,
      controlHeightSM: 28,
      fontFamily:
        "-apple-system, BlinkMacSystemFont, 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei UI', 'Microsoft YaHei', sans-serif",
      fontFamilyCode:
        "'JetBrains Mono', 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace",
    },
    components: {
      Menu: {
        darkItemBg: '#11131A',
        darkSubMenuItemBg: '#11131A',
        darkPopupBg: '#181C26',
        darkItemColor: '#9CA5B8',
        darkItemHoverBg: '#1B1F2A',
        darkItemHoverColor: '#F4F6FA',
        darkItemSelectedBg: '#212634',
        darkItemSelectedColor: '#F4F6FA',
        itemHeight: 40,
        itemBorderRadius: 8,
        subMenuItemBorderRadius: 8,
        itemMarginInline: 10,
        itemMarginBlock: 4,
        fontSize: 14,
        iconSize: 16,
        iconMarginInlineEnd: 10,
        activeBarBorderWidth: 0,
      },
      Select: {
        optionSelectedBg: isDark ? '#1B2740' : '#EEF3FD',
        optionSelectedColor: isDark ? '#7AA7F9' : '#1D5BD6',
        optionActiveBg: isDark ? '#1D222E' : '#F5F6F8',
      },
      Tree: {
        indentSize: 20,
        titleHeight: 30,
        nodeSelectedBg: isDark ? '#1B2740' : '#EEF3FD',
        nodeSelectedColor: isDark ? '#7AA7F9' : '#1D5BD6',
      },
      Card: { borderRadiusLG: 10, paddingLG: 20, headerFontSize: 16 },
      Drawer: { footerPaddingBlock: 12, footerPaddingInline: 20 },
      Button: {
        fontWeight: 500,
        borderRadius: 8,
        borderRadiusSM: 6,
        contentFontSize: 14,
        contentFontSizeSM: 13,
        contentFontSizeLG: 15,
        contentLineHeightSM: 1.385,
        paddingInline: 16,
        paddingInlineSM: 10,
        defaultShadow: 'none',
        primaryShadow: 'none',
      },
      Table: {
        fontSize: 14,
        cellPaddingBlockMD: 13,
        cellPaddingInlineMD: 16,
        cellPaddingBlockSM: 9,
        cellPaddingInlineSM: 12,
        headerBg: isDark ? '#181C26' : '#F8F9FB',
        headerColor: isDark ? '#99A1B3' : '#525866',
        headerSplitColor: 'transparent',
        rowHoverBg: isDark ? '#1A1E29' : '#F6F8FC',
      },
      Tag: {
        fontSizeSM: 12,
        defaultBg: isDark ? '#1D222E' : '#F2F4F8',
        defaultColor: isDark ? '#D0D6E2' : '#343B48',
      },
      Tabs: {
        titleFontSize: 14,
        horizontalItemPadding: '12px 0',
      },
      Modal: { borderRadiusLG: 12, titleFontSize: 16 },
    },
  };
}

export const ADMIN_SIDEBAR_VARS: Record<string, string> = {
  '--pm-sidebar-bg': '#11131A',
  '--pm-sidebar-hover': '#1B1F2A',
  '--pm-sidebar-active': '#212634',
  '--pm-sidebar-text': '#9CA5B8',
  '--pm-sidebar-text-active': '#F4F6FA',
  '--pm-sidebar-accent': '#5C8FF5',
  '--pm-sidebar-border': 'rgba(255, 255, 255, 0.07)',
};

export interface ChartCssPalette {
  primary: string;
  primaryAreaStart: string;
  primaryAreaEnd: string;
  barNeutral: string;
  ink: string;
  amber: string;
  emerald: string;
  muted: string;
  text: string;
  textSecondary: string;
  border: string;
  bgElevated: string;
}

export function readChartCssPalette(target?: Element | null): ChartCssPalette {
  const root = target ?? document.documentElement;
  const style = getComputedStyle(root);
  const isDark = root.getAttribute('data-theme') === 'dark';
  const pick = (name: string, fallback: string) => style.getPropertyValue(name).trim() || fallback;
  return {
    primary: pick('--ant-color-primary', isDark ? '#4B83F2' : '#1D5BD6'),
    primaryAreaStart: isDark ? 'rgba(75, 131, 242, 0.22)' : 'rgba(29, 91, 214, 0.14)',
    primaryAreaEnd: isDark ? 'rgba(75, 131, 242, 0.00)' : 'rgba(29, 91, 214, 0.00)',
    barNeutral: isDark ? '#2B3244' : '#D5DCE8',
    ink: pick('--ant-color-text', isDark ? '#EDF0F7' : '#1E2433'),
    amber: pick('--ant-color-warning', isDark ? '#F5A524' : '#C27803'),
    emerald: pick('--ant-color-success', isDark ? '#2AC38B' : '#0E8A5F'),
    muted: isDark ? '#59637A' : '#949EB0',
    text: pick('--ant-color-text', isDark ? '#EDF0F7' : '#13161F'),
    textSecondary: pick('--ant-color-text-secondary', isDark ? '#99A1B3' : '#525866'),
    border: pick('--ant-color-border', isDark ? '#252A38' : '#E2E5EC'),
    bgElevated: pick('--ant-color-bg-elevated', isDark ? '#1B1F2B' : '#FFFFFF'),
  };
}
