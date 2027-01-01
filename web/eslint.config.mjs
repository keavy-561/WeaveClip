// ESLint 9 扁平配置（T01：前端 lint 真实接入）
// 原则： correctness 规则保持 error；与既有代码风格冲突的历史规则显式关闭并注明原因。
import js from '@eslint/js';
import tseslint from 'typescript-eslint';
import reactHooks from 'eslint-plugin-react-hooks';

export default tseslint.config(
  { ignores: ['dist/**', 'node_modules/**', 'coverage/**', 'src/vite-env.d.ts'] },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  {
    files: ['src/**/*.{ts,tsx}'],
    plugins: { 'react-hooks': reactHooks },
    languageOptions: {
      globals: {
        window: 'readonly',
        document: 'readonly',
        navigator: 'readonly',
        console: 'readonly',
        setTimeout: 'readonly',
        clearTimeout: 'readonly',
        setInterval: 'readonly',
        clearInterval: 'readonly',
        requestAnimationFrame: 'readonly',
        cancelAnimationFrame: 'readonly',
        localStorage: 'readonly',
        sessionStorage: 'readonly',
        fetch: 'readonly',
        URL: 'readonly',
        URLSearchParams: 'readonly',
        Blob: 'readonly',
        File: 'readonly',
        FileReader: 'readonly',
        FormData: 'readonly',
        WebSocket: 'readonly',
        EventSource: 'readonly',
        AbortController: 'readonly',
        crypto: 'readonly',
        location: 'readonly',
        history: 'readonly',
        alert: 'readonly',
        confirm: 'readonly',
        performance: 'readonly',
        HTMLElement: 'readonly',
        HTMLCanvasElement: 'readonly',
        HTMLVideoElement: 'readonly',
        HTMLAudioElement: 'readonly',
        HTMLInputElement: 'readonly',
        HTMLDivElement: 'readonly',
        Element: 'readonly',
        Event: 'readonly',
        KeyboardEvent: 'readonly',
        MouseEvent: 'readonly',
        PointerEvent: 'readonly',
        DragEvent: 'readonly',
        CustomEvent: 'readonly',
        MessageEvent: 'readonly',
        MediaRecorder: 'readonly',
        MediaStream: 'readonly',
        AudioContext: 'readonly',
        Image: 'readonly',
        ResizeObserver: 'readonly',
        IntersectionObserver: 'readonly',
        MutationObserver: 'readonly',
        DOMParser: 'readonly',
        Intl: 'readonly',
        structuredClone: 'readonly',
        queueMicrotask: 'readonly',
        atob: 'readonly',
        btoa: 'readonly',
        TextEncoder: 'readonly',
        TextDecoder: 'readonly',
        React: 'readonly',
        JSX: 'readonly',
        NodeJS: 'readonly',
        RequestInit: 'readonly',
        Response: 'readonly',
        Headers: 'readonly',
        Worker: 'readonly',
        Notification: 'readonly',
        getComputedStyle: 'readonly',
        matchMedia: 'readonly',
        self: 'readonly',
        globalThis: 'readonly',
      },
    },
    rules: {
      ...reactHooks.configs.recommended.rules,
      // 既有代码大量使用显式 any 与后端 JSON 弱类型对接；逐步收紧，先不阻断
      '@typescript-eslint/no-explicit-any': 'off',
      // 空接口/命名空间在类型声明中有用途
      '@typescript-eslint/no-empty-object-type': 'off',
      // 历史代码存在非空断言与 require 风格导入以外的宽松写法
      '@typescript-eslint/no-non-null-assertion': 'off',
      // 未使用变量：允许 _ 前缀占位（解构丢弃、回调占位参数）
      '@typescript-eslint/no-unused-vars': ['error', {
        argsIgnorePattern: '^_',
        varsIgnorePattern: '^_',
        caughtErrorsIgnorePattern: '^_',
        destructuredArrayIgnorePattern: '^_',
      }],
      // useEffect 依赖完整性历史上未强制；降为 warn 逐步治理
      'react-hooks/exhaustive-deps': 'warn',
      // 允许条件语句中的常量循环（轮询模式）
      'no-constant-condition': ['error', { checkLoops: false }],
      // 后端字段命名含下划线/混合风格，不做命名强制
      'no-useless-escape': 'warn',
      // 先声明、闭包内先读后赋值的轮询 timer 模式合法（Editor/renderProgress）
      'prefer-const': ['error', { ignoreReadBeforeAssign: true }],
    },
  },
  {
    // 测试文件放宽：mock 大量使用 any 与非空断言
    files: ['src/**/__tests__/**', 'src/**/*.test.{ts,tsx}', 'src/test/**'],
    rules: {
      '@typescript-eslint/no-explicit-any': 'off',
      '@typescript-eslint/no-unused-expressions': 'off',
      'react-hooks/rules-of-hooks': 'off',
    },
  },
);
