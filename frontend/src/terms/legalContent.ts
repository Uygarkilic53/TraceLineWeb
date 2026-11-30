/**
 * Traceline Portfolio Legal Content: Terms of Service & Privacy Policy
 */

export interface LegalSection {
  title: string;
  content: string;
}

export interface LegalDocument {
  title: string;
  subtitle: string;
  version: string;
  effectiveDate: string;
  sections: LegalSection[];
}

export const TERMS_OF_SERVICE: LegalDocument = {
  title: 'Traceline Developer Accord & Terms of Service',
  subtitle: 'The non-binding guidelines of high-velocity software craftsmanship',
  version: '2.4-portfolio',
  effectiveDate: 'November 2026',
  sections: [
    {
      title: '1. The Zero-Latency Commitment',
      content:
        'By accessing Traceline, you pledge to celebrate instant UI updates, sub-50ms transitions, and seamless drag-and-drop. Deliberate introduction of artificial loading spinners into high-velocity workflows is strictly discouraged.',
    },
    {
      title: '2. The Fractional Indexing Harmony',
      content:
        'Card positions are computed via double-precision fractional mathematics. You agree to treat position gaps below 0.0001 with respect and allow automated background rebalancers to restore algebraic equilibrium without panic.',
    },
    {
      title: '3. Optimistic Concurrency Control (OCC) Pact',
      content:
        'When concurrent edits occur and HTTP 409 Conflict emerges, software engineers agree not to blame their teammates. Instead, review the active conflict banner, inspect the version diff, and synchronize gracefully.',
    },
    {
      title: '4. Tenant Isolation & Workspace Sovereignty',
      content:
        'Each workspace represents an isolated team boundary. Client-supplied IDs are cross-validated against workspace_id at all database query boundaries. No cross-tenant gravitational leakage is tolerated.',
    },
    {
      title: '5. Portfolio & Sandbox Nature',
      content:
        'Traceline is a high-performance demonstration project showcasing Go Echo, Vue 3, PostgreSQL, Redis, and custom Argon2id authentication. All simulated project tasks and issues are purely for showcase purposes.',
    },
  ],
};

export const PRIVACY_POLICY: LegalDocument = {
  title: 'Traceline Data Sovereignty & Privacy Manifesto',
  subtitle: 'Minimal collection, cryptographic security, zero behavioral tracking',
  version: '2.4-portfolio',
  effectiveDate: 'November 2026',
  sections: [
    {
      title: '1. What We Collect and Store',
      content:
        'We collect only what is strictly necessary to power your workspace: your verified work email address, your display name, and your Argon2id password hash. We never store plain-text passwords or secret credentials.',
    },
    {
      title: '2. The Cookie Doctrine',
      content:
        'Traceline sets strictly necessary HttpOnly cookies (refresh_token for 14-day session rotation and oauth_state for 10-minute OAuth CSRF protection) alongside strictly necessary browser storage (traceline_access_token, traceline_user, and traceline_cookie_consent). Optional preference storage (traceline-theme for theme mode and traceline_onboarding_skipped for dismissed onboarding) is only persisted if you enable Preferences in Cookie Preferences. We use zero third-party analytics, advertising, or behavioral tracking cookies.',
    },
    {
      title: '3. Maildog Sandbox Email Delivery',
      content:
        'Password reset requests are processed through our isolated Maildog sandbox environment. This ensures transactional emails are verified, inspected, and delivered securely without exposing live user mailboxes to spam.',
    },
    {
      title: '4. Data Erasure & Rights',
      content:
        'You retain absolute ownership over all created issues, columns, and sprint cycles. You can delete your account or reset your security tokens at any time with instantaneous cryptographic revocation.',
    },
  ],
};
