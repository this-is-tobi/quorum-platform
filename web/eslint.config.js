import antfu from '@antfu/eslint-config'

// The app formats in `en`. A format that names no locale takes the reader's, which no unit test sees: Bun's runner is
// `en-US` on every machine.
const formatsWithNoLocale = [
  'CallExpression[callee.property.name=/^toLocale(Date|Time)?String$/]',
  ':matches(CallExpression, NewExpression)[callee.object.name=\'Intl\'][callee.property.name=/^(DateTimeFormat|DisplayNames|DurationFormat|ListFormat|NumberFormat|PluralRules|RelativeTimeFormat)$/]',
].map(format => ({
  message: 'Name the locale, `en`, as in `toLocaleString(\'en\')` or `new Intl.NumberFormat(\'en\')`: with none, the reader\'s is taken.',
  // The type too: esquery reads a name that is not there as the word `undefined`.
  selector: `${format}:matches([arguments.length=0], [arguments.0.type='Identifier'][arguments.0.name='undefined'], [arguments.0.type='ArrayExpression'][arguments.0.elements.length=0])`,
}))

// The owner's template's options (packages/eslint-config of template-monorepo-ts),
// with one difference: no HTML is ever rendered from a string here (Decision 29), so
// vue/no-v-html is an error where the template turns it off.
export default antfu(
  {
    stylistic: {
      overrides: {
        'antfu/if-newline': 'off',
        'jsonc/sort-keys': 'off',
        'no-console': 'off',
        'style/comma-dangle': ['error', 'always-multiline'],
        'style/quote-props': ['error', 'as-needed', { keywords: false, unnecessary: true }],
        'style/brace-style': ['error', '1tbs', { allowSingleLine: true }],
        'style/max-statements-per-line': ['error', { max: 2 }],
        'ts/ban-ts-comment': 'off',
        'unicorn/error-message': 'off', // Disabled due to compatibility issue with ESLint 9.25+
        'unused-imports/no-unused-imports': 'error',
        'unused-imports/no-unused-vars': ['error', { vars: 'all', varsIgnorePattern: '^_', args: 'after-used', argsIgnorePattern: '^_', caughtErrors: 'all', caughtErrorsIgnorePattern: '^_', destructuredArrayIgnorePattern: '^_' }],
        'vue/no-irregular-whitespace': 'off',
        'vue/script-indent': 'off',
      },
    },
    typescript: true,
    yaml: {
      overrides: {
        'yaml/quotes': ['error', { prefer: 'double' }],
        'yaml/indent': ['error', 2, { indentBlockSequences: false }],
      },
    },
    ignores: [
      '**/node_modules',
      '**/pnpm-lock.yaml',
      '**/.turbo',
      '**/dist/',
      '**/types/',
      '**/coverage/',
      '**/playwright-report/',
      '**/test-results/',
      '**/templates/**/*.{yaml,yml}',
      '**/Chart.yaml',
      '**/*.d.ts',
      '**/*.md/*.js',
      '**/*.md/*.ts',
    ],
  },
).override('antfu/node/rules', {
  rules: {
    'node/prefer-global/process': ['error', 'always'],
    'node/prefer-global/console': ['error', 'always'],
    'node/prefer-global/buffer': ['error', 'always'],
  },
}).append({
  // What holds the policy (Decision 8): the app is served under a policy that refuses a style
  // attribute, markup written from a string and any Trusted Types policy but Vue's own, so the
  // calls and templates that would break it are refused where they are written. Each rule has a
  // test in src/lint.spec.ts, so removing one fails it. A rule given here replaces the antfu
  // configuration's options for the same rule, so those are repeated.
  name: 'quorum-platform/policy',
  files: ['**/*.{ts,vue}'],
  rules: {
    'vue/no-static-inline-styles': ['error', { allowBinding: true }],
    'vue/no-v-html': 'error',
    'vue/no-restricted-html-elements': ['error', 'style', 'script'],
    'vue/no-restricted-static-attribute': ['error', { key: 'as', value: 'style' }, { key: 'as', value: 'script' }],
    'no-restricted-properties': [
      'error',
      { message: 'Use `Object.getPrototypeOf` or `Object.setPrototypeOf` instead.', property: '__proto__' },
      { message: 'Use `Object.defineProperty` instead.', property: '__defineGetter__' },
      { message: 'Use `Object.defineProperty` instead.', property: '__defineSetter__' },
      { message: 'Use `Object.getOwnPropertyDescriptor` instead.', property: '__lookupGetter__' },
      { message: 'Use `Object.getOwnPropertyDescriptor` instead.', property: '__lookupSetter__' },
      ...['innerHTML', 'outerHTML', 'insertAdjacentHTML', 'srcdoc', 'createContextualFragment']
        .map(property => ({ message: `${property} writes markup from a string, which the policy refuses: build the nodes in a template.`, property })),
    ],
    'no-restricted-globals': [
      'error',
      { message: 'Use `globalThis` instead.', name: 'global' },
      { message: 'Use `globalThis` instead.', name: 'self' },
      { message: 'DOMParser turns a string into nodes, which the policy refuses: build the nodes in a template.', name: 'DOMParser' },
    ],
    'no-restricted-syntax': [
      'error',
      'TSEnumDeclaration[const=true]',
      'TSExportAssignment',
      {
        message: 'The one Trusted Types policy is Vue\'s own, `vue`: do not create another.',
        selector: 'CallExpression[callee.property.name=\'createPolicy\']',
      },
      ...formatsWithNoLocale,
    ],
    // `no-restricted-syntax` does not read a template. The first three entries are antfu's.
    'vue/no-restricted-syntax': ['error', 'DebuggerStatement', 'LabeledStatement', 'WithStatement', ...formatsWithNoLocale],
    'no-restricted-imports': ['error', {
      paths: [
        { name: 'cn', message: 'Import `cn` from `~/lib/cn`.' },
        { name: 'lucide-vue-next', message: 'Import from `@lucide/vue`, which is not deprecated.' },
        { name: 'reka-ui', importNames: ['SelectRoot'], message: 'Every select is the native one (`~/components/ui/native-select`).' },
      ],
      patterns: [
        { group: ['vue-sonner/lib/umd/**', 'vue-sonner/**/*.umd*'], message: 'The UMD build of vue-sonner injects a <style> with no nonce: import its ESM entry.' },
      ],
    }],
  },
})
