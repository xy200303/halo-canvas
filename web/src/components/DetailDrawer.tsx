import { EditOutlined } from '@ant-design/icons';
import { Button, Descriptions, Drawer, Space } from 'antd';
import type { ReactNode } from 'react';

export interface DetailFieldItem {
  key: string;
  label: string;
  children: ReactNode;
  span?: number;
}

export interface DetailSection {
  key: string;
  title?: string;
  column?: number;
  items: DetailFieldItem[];
}

export interface DetailDrawerProps {
  open: boolean;
  title: ReactNode;
  width?: number;
  onClose: () => void;
  onEdit?: () => void;
  editLabel?: string;
  sections?: DetailSection[];
  children?: ReactNode;
}

export function DetailDrawer({
  open,
  title,
  width = 560,
  onClose,
  onEdit,
  editLabel = '编辑',
  sections = [],
  children,
}: DetailDrawerProps) {
  return (
    <Drawer
      open={open}
      title={title}
      width={width}
      onClose={onClose}
      extra={
        onEdit ? (
          <Space>
            <Button
              type="primary"
              size="small"
              icon={<EditOutlined />}
              onClick={() => {
                onClose();
                onEdit();
              }}
            >
              {editLabel}
            </Button>
          </Space>
        ) : undefined
      }
    >
      <div style={{ display: 'flex', flexDirection: 'column', gap: 20 }}>
        {sections.map((sec) => (
          <Descriptions
            key={sec.key}
            title={sec.title}
            bordered
            size="small"
            column={sec.column ?? 1}
            items={sec.items.map((it) => ({
              key: it.key,
              label: it.label,
              children: it.children,
              span: it.span,
            }))}
          />
        ))}
        {children}
      </div>
    </Drawer>
  );
}
