# alp

## To do

### Setup
- [x] Meta app: add `instagram_manage_insights` and `instagram_branded_content_ads_brand` to the use case
- [ ] Meta app: create a Facebook Login for Business configuration (General, user access token) with `instagram_basic`, `pages_show_list`, `pages_read_engagement`, `business_management`, `instagram_manage_insights`, `instagram_branded_content_ads_brand`
- [ ] Meta app: turn on "Require App Secret" (localhost redirects are allowed automatically in development mode)
- [ ] Meta app: add each person who will connect an account as a tester
- [ ] Put `META_APP_ID`, `META_APP_SECRET`, `META_CONFIG_ID`, `META_REDIRECT_URL`, `TOKEN_KEY` in `.env` and `.env.example`
- [ ] Give jmetzg11@gmail.com the `admin` role in Supabase `app_metadata`
- [ ] `go mod tidy` (scs is still marked indirect)

### Connect Instagram
- [x] Migration: `companies` and `company_users`; add `company_id`, `page_id` and `fb_user_id` to `accounts`; make `token_expires_at` nullable
- [x] `internal/meta`: Graph API client (v26.0) that sends `appsecret_proof` on every call
- [x] `internal/models`: accounts (connect, list for company, all, get) and companies (company for user)
- [x] `GET /auth/facebook`: save a random `state` in the session, redirect to the login dialog with `config_id`
- [x] `GET /auth/facebook/callback`: check `state`, exchange the code, get a long-lived token, read `/me/accounts`, save each Page's Instagram account under the user's company
- [x] Home: prompt to connect when the company has no accounts
- [ ] Add each client login to its company in SQL (`company_users`)
- [ ] Encrypt `accounts.access_token` at rest (AES-GCM with `TOKEN_KEY`)
- [ ] Admins see every account and can switch between them
- [ ] When a token is revoked (error 190), mark the account and prompt to reconnect

### Dashboard (live Graph API queries)
- [ ] Posts page: the account's media with views and engagement
- [ ] Collabs the account started (`collaborators`)
- [ ] Collabs others invited the account to (`collaborative_media`)
- [ ] Paid-partnership posts that tag the account (`instagram_branded_content_ads_brand`): check which endpoint and fields this unlocks
- [ ] Insights: reach, views and interactions per post (`{media-id}/insights`) and per account (`{ig-user-id}/insights`)
- [ ] Add the Instagram CDN to the CSP `img-src`

### Later
- [ ] Partnerships: partners, categories, linking posts to partners
- [ ] Totals per partner and per category
- [ ] Data deletion callback in the Meta app settings
- [ ] Deploy to Fly.io, then add `https://<app>.fly.dev/auth/facebook/callback` to Valid OAuth Redirect URIs and set `META_REDIRECT_URL` in `fly secrets`
- [ ] Caching, if live queries get slow
- [ ] App Review and Business Verification, if the app ever goes public
