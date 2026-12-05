/**
 * @fileoverview Forke Platform
 * @copyright (c) 2026 Forke Inc. (https://www.forke.space/)
 *
 * Source-Available License (Non-Commercial / Fair Source).
 * This source code is open for inspection, learning, and personal development.
 * Commercial use, hosting, or resale as a paid service without an explicit
 * commercial license from Forke Inc. is strictly prohibited.
 */

import { Head, Html, Main, NextScript } from 'next/document';

export default function Document() {
  return (
    <Html lang="en">
      <Head>
        <link rel="stylesheet" href="/cookie-preferences.css?v=2" />
        <script src="/cookie-preferences.js?v=2" defer />
        <link rel="icon" href="/forke-mark.png" type="image/png" />
        <meta name="theme-color" content="#151414" />
      </Head>
      <body>
        <Main />
        <NextScript />
      </body>
    </Html>
  );
}
