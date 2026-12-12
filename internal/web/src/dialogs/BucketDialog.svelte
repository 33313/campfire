<script>
  import Dialog from "../components/Dialog.svelte";
  import BucketPicker from "../components/BucketPicker.svelte";

  let { value = 0, close } = $props();
</script>

<Dialog title="Bucket" {close}>
  {#snippet body()}
    <BucketPicker {value} onpick={(id) => close(id)} />
  {/snippet}
</Dialog>
