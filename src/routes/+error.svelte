<script lang="ts">
	import { PageHeader } from '@smykla-skalski/sui';
	import { page } from '$app/stores';
</script>

<section class="space-y-3">
	<PageHeader title="Something failed" />
	<p class="text-secondary">{$page.error?.message ?? 'Unexpected error'}</p>
</section>
