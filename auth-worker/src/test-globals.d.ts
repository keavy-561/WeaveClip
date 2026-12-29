/** 最小化的 node:test / node:assert 类型声明：仓库不引入 @types/node，测试用 Node 内置运行器执行。 */

declare module 'node:test' {
  export function test(name: string, fn: () => void | Promise<void>): void;
}

declare module 'node:assert/strict' {
  interface Assert {
    equal(actual: unknown, expected: unknown, message?: string): void;
    deepEqual(actual: unknown, expected: unknown, message?: string): void;
    ok(value: unknown, message?: string): void;
    notEqual(actual: unknown, expected: unknown, message?: string): void;
    match(value: string, regExp: RegExp, message?: string): void;
    rejects(promise: Promise<unknown>, error?: RegExp | ((err: unknown) => boolean), message?: string): Promise<void>;
  }
  const assert: Assert;
  export default assert;
}