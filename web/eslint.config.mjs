import js from '@eslint/js';
import tseslint from 'typescript-eslint';

export default tseslint.config(
  { ignores: ['dist/**', 'node_modules/**', 'vendor/**', 'src/routeTree.gen.ts'] },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  {
    files: ['scripts/**/*.mjs'],
    languageOptions: {
      globals: {
        console: 'readonly',
        process: 'readonly',
      },
    },
  },
  {
    files: ['src/**/*.{ts,tsx}'],
    ignores: ['src/api/client.ts'],
    rules: {
      'no-restricted-globals': [
        'error',
        {
          name: 'fetch',
          message: 'Direct fetch() is forbidden outside src/api/client.ts. Use adminRequest() instead.',
        },
      ],
      'no-restricted-imports': [
        'error',
        {
          paths: [
            {
              name: 'axios',
              message: 'axios is forbidden. Use src/api/client.ts instead.',
            },
            {
              name: 'antd',
              message: 'Ant Design is removed. Use shadcn/ui + Base UI components under src/components/ui instead.',
            },
            {
              name: 'react-router',
              message: 'React Router is removed. Use @tanstack/react-router instead.',
            },
            {
              name: 'react-router-dom',
              message: 'React Router is removed. Use @tanstack/react-router instead.',
            },
          ],
          patterns: [
            {
              group: ['antd/*', '@ant-design/*', '@radix-ui/*', 'react-router/*', 'react-router-dom/*'],
              message: 'Legacy Ant Design, Radix UI and React Router packages are forbidden; use @base-ui/react and @tanstack/react-router.',
            },
          ],
        },
      ],
    },
  },
);
